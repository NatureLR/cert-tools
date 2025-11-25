package certtools

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/naturelr/cert-tools/frontend"
	"k8s.io/klog/v2"
)

// filteredFS wraps an fs.FS and prevents access to files we don't want served (e.g. .go sources).
type filteredFS struct{ fs.FS }

func (f filteredFS) Open(name string) (fs.File, error) {
	if strings.HasSuffix(name, ".go") {
		return nil, fs.ErrNotExist
	}
	return f.FS.Open(name)
}

func parseCert(ca []byte) (*x509.Certificate, error) {
	caBlock, _ := pem.Decode(ca)
	if caBlock == nil {
		return nil, fmt.Errorf("failed to parse certificate PEM")
	}
	caDer, err := x509.ParseCertificate(caBlock.Bytes)
	if err != nil {
		return nil, err
	}
	return caDer, err
}

type Info struct {
	CommonName         string   `json:"common_name"`         // CN
	Country            []string `json:"country"`             // C
	Organization       []string `json:"organization"`        // O
	OrganizationalUnit []string `json:"organizational_unit"` // Ou
	Locality           []string `json:"locality"`            // L
	Province           []string `json:"province"`            // ST
}

type Subject struct {
	Info
}
type Issuer struct {
	Info
}

type CertInfoResp struct {
	Subject      Subject  `json:"subject"`       // 主题
	Issuer       Issuer   `json:"issuer"`        // 颁发者
	NotBefore    string   `json:"not_before"`    // 有效期开始
	NotAfter     string   `json:"not_after"`     // 有效期结束
	SerialNumber string   `json:"serial_number"` // 序列号
	DNSNames     []string `json:"dns_names"`     // DNS名称
	IPAddresses  []string `json:"ip_addresses"`  // IP地址
	RootCA       bool     `json:"root_ca"`       // 是否是根CA
	Validity     int      `json:"validity"`      // 有效期
}

type CommonResp struct {
	Data any    `json:"data"`
	Msg  string `json:"msg"`
	Code int    `json:"code"`
}

func certInfoHandle(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		klog.Error(err)
		return
	}
	if len(body) == 0 {
		httpErr(w, "请求体不能为空")
		return
	}

	cert, err := parseCert(body)
	if err != nil {
		httpErr(w, "解析证书失败: "+err.Error())
		return
	}

	certinfo := CertInfoResp{
		Subject: Subject{
			Info: Info{
				CommonName:         cert.Subject.CommonName,
				Country:            cert.Subject.Country,
				Organization:       cert.Subject.Organization,
				OrganizationalUnit: cert.Subject.OrganizationalUnit,
				Locality:           cert.Subject.Locality,
				Province:           cert.Subject.Province,
			}},
		Issuer: Issuer{
			Info: Info{
				CommonName:         cert.Issuer.CommonName,
				Country:            cert.Issuer.Country,
				Organization:       cert.Issuer.Organization,
				OrganizationalUnit: cert.Issuer.OrganizationalUnit,
				Locality:           cert.Issuer.Locality,
				Province:           cert.Issuer.Province,
			}},
		NotBefore:    cert.NotBefore.Local().String(),
		NotAfter:     cert.NotAfter.Local().String(),
		Validity:     int(cert.NotAfter.Sub(cert.NotBefore).Seconds() / 86400), // 有效期天数
		SerialNumber: cert.SerialNumber.String(),
		DNSNames:     cert.DNSNames,
		RootCA:       cert.IsCA,
		IPAddresses: func(ips []net.IP) []string {
			var ipStrs []string
			for _, ip := range ips {
				ipStrs = append(ipStrs, ip.String())
			}
			return ipStrs
		}(cert.IPAddresses),
	}

	httpOk(w, certinfo)
}

// Generate certificate request/response
type GenerateReq struct {
	Domain    string   `json:"domain"`
	Validity  int      `json:"validity"` // days
	IPs       []string `json:"ips"`
	CaCertPEM string   `json:"ca_cert_pem,omitempty"`
	CaKeyPEM  string   `json:"ca_key_pem,omitempty"`
}

type GenerateResp struct {
	CertPEM   string `json:"cert_pem"`
	KeyPEM    string `json:"key_pem"`
	CaCertPEM string `json:"ca_cert_pem,omitempty"`
	CaKeyPEM  string `json:"ca_key_pem,omitempty"`
}

func generateCertHandle(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	// only allow POST
	if r.Method != http.MethodPost {
		httpErr(w, "仅支持 POST 方法")
		return
	}

	var req GenerateReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpErr(w, "解析请求失败: "+err.Error())
		return
	}

	if strings.TrimSpace(req.Domain) == "" {
		httpErr(w, "domain 不能为空")
		return
	}

	days := req.Validity
	if days <= 0 {
		days = 365
	}

	// generate RSA key for server cert
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		httpErr(w, "生成私钥失败: "+err.Error())
		return
	}

	serialNumberLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialNumberLimit)
	if err != nil {
		httpErr(w, "生成序列号失败: "+err.Error())
		return
	}

	notBefore := time.Now()
	notAfter := notBefore.Add(time.Duration(days) * 24 * time.Hour)

	// build template
	tpl := x509.Certificate{
		SerialNumber: serialNumber,
		Subject:      pkix.Name{CommonName: req.Domain},
		NotBefore:    notBefore,
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{req.Domain},
	}

	// parse IPs
	for _, s := range req.IPs {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if ip := net.ParseIP(s); ip != nil {
			tpl.IPAddresses = append(tpl.IPAddresses, ip)
		}
	}

	// Prepare CA: either parse provided CA or generate a new CA
	var caCert *x509.Certificate
	var caPriv crypto.Signer
	var caCertPEMOut string
	var caKeyPEMOut string

	if strings.TrimSpace(req.CaCertPEM) != "" && strings.TrimSpace(req.CaKeyPEM) != "" {
		// parse provided CA cert
		c, err := parseCert([]byte(req.CaCertPEM))
		if err != nil {
			httpErr(w, "解析提供的 CA 证书失败: "+err.Error())
			return
		}
		caCert = c

		// parse provided CA private key: try PKCS#1 (RSA), PKCS#8, then EC private key
		keyBlock, _ := pem.Decode([]byte(req.CaKeyPEM))
		if keyBlock == nil {
			httpErr(w, "无法解析提供的 CA 私钥 PEM")
			return
		}

		var parsed any
		// try PKCS#1 (RSA)
		if k, err := x509.ParsePKCS1PrivateKey(keyBlock.Bytes); err == nil {
			parsed = k
		} else if k2, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes); err == nil {
			parsed = k2
		} else if k3, err := x509.ParseECPrivateKey(keyBlock.Bytes); err == nil {
			parsed = k3
		} else {
			httpErr(w, "解析 CA 私钥失败: 非法或不支持的私钥格式")
			return
		}

		switch k := parsed.(type) {
		case *rsa.PrivateKey:
			caPriv = k
		case *ecdsa.PrivateKey:
			caPriv = k
		default:
			httpErr(w, "CA 私钥类型不受支持（仅支持 RSA 或 ECDSA）")
			return
		}

		// echo back provided CA cert/key (key only if provided)
		caCertPEMOut = req.CaCertPEM
		caKeyPEMOut = req.CaKeyPEM
	} else {
		// generate a new RSA CA (4096)
		rsaCA, err := rsa.GenerateKey(rand.Reader, 4096)
		if err != nil {
			httpErr(w, "生成 CA 私钥失败: "+err.Error())
			return
		}
		caSerialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
		caSerial, err := rand.Int(rand.Reader, caSerialLimit)
		if err != nil {
			httpErr(w, "生成 CA 序列号失败: "+err.Error())
			return
		}
		caTpl := x509.Certificate{
			SerialNumber:          caSerial,
			Subject:               pkix.Name{CommonName: req.Domain + " CA"},
			NotBefore:             time.Now(),
			NotAfter:              time.Now().AddDate(10, 0, 0), // CA 有效期 10 年
			KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
			IsCA:                  true,
			BasicConstraintsValid: true,
		}
		// create self-signed CA cert using generated RSA key
		caDer, err := x509.CreateCertificate(rand.Reader, &caTpl, &caTpl, rsaCA.Public(), rsaCA)
		if err != nil {
			httpErr(w, "生成 CA 证书失败: "+err.Error())
			return
		}
		caCert = &caTpl
		// ensure the generated CA private key implements crypto.Signer
		caPriv = rsaCA

		// encode CA cert/key PEM
		var sb strings.Builder
		if err := pem.Encode(&sb, &pem.Block{Type: "CERTIFICATE", Bytes: caDer}); err != nil {
			httpErr(w, "编码 CA 证书 PEM 失败: "+err.Error())
			return
		}
		caCertPEMOut = sb.String()

		var sbk strings.Builder
		if err := pem.Encode(&sbk, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(rsaCA)}); err != nil {
			httpErr(w, "编码 CA 私钥 PEM 失败: "+err.Error())
			return
		}
		caKeyPEMOut = sbk.String()
	}

	// create server cert signed by CA
	derBytes, err := x509.CreateCertificate(rand.Reader, &tpl, caCert, priv.Public(), caPriv)
	if err != nil {
		httpErr(w, "生成证书失败: "+err.Error())
		return
	}

	// encode cert PEM
	certPEM := &strings.Builder{}
	if err := pem.Encode(certPEM, &pem.Block{Type: "CERTIFICATE", Bytes: derBytes}); err != nil {
		httpErr(w, "编码证书 PEM 失败: "+err.Error())
		return
	}

	// encode key PEM
	keyPEM := &strings.Builder{}
	if err := pem.Encode(keyPEM, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)}); err != nil {
		httpErr(w, "编码私钥 PEM 失败: "+err.Error())
		return
	}

	resp := GenerateResp{CertPEM: certPEM.String(), KeyPEM: keyPEM.String(), CaCertPEM: caCertPEMOut}
	// Only include CA private key in response if we generated it or it was provided
	if caKeyPEMOut != "" {
		resp.CaKeyPEM = caKeyPEMOut
	}
	httpOk(w, resp)
}

func httpOk(w http.ResponseWriter, data any) {
	httpResp(w, data, "success", 0)
}

func httpErr(w http.ResponseWriter, msg string) {
	httpResp(w, nil, msg, 1)
}

func httpResp(w http.ResponseWriter, data any, msg string, code int) {
	ret, err := json.Marshal(CommonResp{
		Data: data,
		Msg:  msg,
		Code: code,
	})
	if err != nil {
		klog.Error(err)
		return
	}

	klog.Info("响应:", string(ret))

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Methods", "GET,POST")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Write(ret)
}

func CertTools(addr, key, cert string) {
	// serve embedded frontend
	sub, err := fs.Sub(frontend.FrontendFiles, "static")
	if err != nil {
		klog.Fatalln("failed to prepare embedded frontend:", err)
	}
	// Serve static files but filter out sensitive source files like .go
	http.Handle("/", http.FileServer(http.FS(filteredFS{sub})))

	http.HandleFunc("/certinfo", certInfoHandle)
	http.HandleFunc("/generate", generateCertHandle)
	svr := http.Server{
		Addr:         addr,
		ReadTimeout:  time.Minute,
		WriteTimeout: time.Minute,
	}

	go func() {
		if key == "" || cert == "" {
			klog.Info("http服务启动成功", addr)
			if err := svr.ListenAndServe(); err != nil {
				klog.Fatalln(err)
			}
		}
	}()

	// 优雅的关闭
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	<-ctx.Done()

	stop()

	timeoutCTX, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := svr.Shutdown(timeoutCTX); err != nil {
		klog.Fatalln(err)
	}
}
