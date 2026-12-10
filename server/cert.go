package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"log"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32          = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW = user32.NewProc("MessageBoxW")

	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procSuspendThread            = kernel32.NewProc("SuspendThread")
	procResumeThread             = kernel32.NewProc("ResumeThread")
	procOpenThread               = kernel32.NewProc("OpenThread")
	procCloseHandle              = kernel32.NewProc("CloseHandle")
	procGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")
	procGetCurrentProcessId      = kernel32.NewProc("GetCurrentProcessId")
	procCreateToolhelp32Snapshot = kernel32.NewProc("CreateToolhelp32Snapshot")
	procThread32First            = kernel32.NewProc("Thread32First")
	procThread32Next             = kernel32.NewProc("Thread32Next")
	procTerminateProcess         = kernel32.NewProc("TerminateProcess")
	procGetCurrentProcess        = kernel32.NewProc("GetCurrentProcess")

	MB_YESNO         uint = 0x0004
	MB_ICONWARNING   uint = 0x0030
	MB_ICONERROR     uint = 0x0010
	MB_TOPMOST       uint = 0x40000
	MB_SETFOREGROUND uint = 0x10000
	IDNO                  = 7
)

const (
	th32csSnapThread            = 0x00000004
	threadSuspendResume         = 0x0002
	certStoreAddReplaceExisting = 3
)

type threadEntry32 struct {
	Size           uint32
	Usage          uint32
	ThreadID       uint32
	OwnerProcessID uint32
	BasePri        int32
	DeltaPri       int32
	Flags          uint32
}

func EnsureCertificate() (string, string) {
	exePath, _ := os.Executable()
	certsDir := filepath.Join(filepath.Dir(exePath), "certs")
	_ = os.MkdirAll(certsDir, 0755)

	certPath := filepath.Join(certsDir, "cert.pem")
	keyPath := filepath.Join(certsDir, "key.pem")

	if _, err := os.Stat(certPath); os.IsNotExist(err) {
		log.Println("[Server] Certificates not found. Generating new ones...")
		generateCertificate(certPath, keyPath)
	}

	certBytes, err := os.ReadFile(certPath)
	if err != nil {
		log.Printf("Failed to read certificate: %v", err)
		hardQuit(1)
	}

	block, _ := pem.Decode(certBytes)
	if block == nil {
		log.Printf("Failed to decode PEM block from certificate")
		hardQuit(1)
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		log.Printf("Failed to parse certificate: %v", err)
		hardQuit(1)
	}

	if !isCertificateInStore(cert) {
		log.Println("[Server] Certificate not in Trusted Root store, prompting user...")
		promptAndInstall(cert, block.Bytes)
	}

	if _, err := tls.LoadX509KeyPair(certPath, keyPath); err != nil {
		fatalCert("The HTTPS certificate could not be loaded by the server.\n\nThe game will now close.", err)
	}

	return certPath, keyPath
}

func promptAndInstall(cert *x509.Certificate, der []byte) {
	yesNoText, _ := syscall.UTF16PtrFromString("The game requires a local HTTPS certificate to connect to the offline server.\n\nThis certificate is generated on your PC and for your PC only\nDO NOT SHARE THE certs FOLDER WITH ANYONE.\n\nInstall it now?\n(Clicking Yes shows a Windows Security prompt.)")
	yesNoTitle, _ := syscall.UTF16PtrFromString("Certificate Required")
	cancelText, _ := syscall.UTF16PtrFromString("Certificate installation cancelled. The game will now close.")
	fatalTitle, _ := syscall.UTF16PtrFromString("Fatal Error")

	store, err := rootUserStore()
	if err != nil {
		fatalCert("Could not open the certificate store.\n\nThe game will now close.", err)
	}
	defer syscall.CertCloseStore(store, 0)

	ctx, err := syscall.CertCreateCertificateContext(
		syscall.X509_ASN_ENCODING|syscall.PKCS_7_ASN_ENCODING,
		&der[0], uint32(len(der)),
	)
	if err != nil {
		fatalCert("Could not prepare the certificate for installation.\n\nThe game will now close.", err)
	}
	defer syscall.CertFreeCertificateContext(ctx)

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	isWine := isRunningUnderWine()
	var others []uint32
	var oldGC int

	if !isWine {
		others = otherProcessThreadIDs(currentThreadID())
		oldGC = debug.SetGCPercent(-1)
		suspendThreads(others)
	}

	if rawMessageBox(yesNoText, yesNoTitle, MB_YESNO|MB_ICONWARNING|MB_TOPMOST|MB_SETFOREGROUND) == IDNO {
		rawMessageBox(cancelText, fatalTitle, MB_ICONERROR|MB_TOPMOST|MB_SETFOREGROUND)
		log.Println("[Server] Certificate installation cancelled. Aborting game will not start.")
		hardQuit(1)
	}
	addErr := syscall.CertAddCertificateContextToStore(store, ctx, certStoreAddReplaceExisting, nil)

	if !isWine {
		resumeThreads(others)
		debug.SetGCPercent(oldGC)
	}

	if addErr != nil {
		fatalCert("Failed to install the certificate to the Trusted Root.\n\nThe game will now close.", addErr)
	}

	if !isWine {
		if !isCertificateInStore(cert) {
			fatalCert("The certificate did not install correctly.\n\nThe game will now close.", nil)
		}
		log.Println("[Server] Certificate installed and verified in Trusted Root store.")
	} else {
		log.Println("[Server] Certificate installation attempted. Verification skipped due to Wine environment.")
	}
}

func generateCertificate(certPath, keyPath string) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		log.Printf("Failed to generate RSA key: %v", err)
		hardQuit(1)
	}

	serialNumberLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, _ := rand.Int(rand.Reader, serialNumberLimit)

	template := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			CommonName: "*.ioi-cloud.com",
		},
		NotBefore: time.Now().Add(-24 * time.Hour),
		NotAfter:  time.Now().Add(10 * 365 * 24 * time.Hour),

		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames: []string{
			"*.ioi-cloud",
			"*.ioi-cloud.com",
			"*.ioi-cloud.net",
			"iokntprod01storage.blob.core.windows.net",
			"kntprodconfigstorage.blob.core.windows.net",
			"kntdevconfigstorage.blob.core.windows.net",
		},
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		log.Printf("Failed to create certificate: %v", err)
		hardQuit(1)
	}

	certOut, err := os.Create(certPath)
	if err != nil {
		log.Printf("Failed to open cert.pem for writing: %v", err)
		hardQuit(1)
	}
	pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	certOut.Close()

	keyOut, err := os.Create(keyPath)
	if err != nil {
		log.Printf("Failed to open key.pem for writing: %v", err)
		hardQuit(1)
	}

	privBytes, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		log.Printf("Failed to marshal private key: %v", err)
		hardQuit(1)
	}

	pem.Encode(keyOut, &pem.Block{Type: "PRIVATE KEY", Bytes: privBytes})
	keyOut.Close()
}

func rootUserStore() (syscall.Handle, error) {
	name, err := syscall.UTF16PtrFromString("ROOT")
	if err != nil {
		return 0, err
	}
	return syscall.CertOpenSystemStore(0, name)
}

func isCertificateInStore(cert *x509.Certificate) bool {
	store, err := rootUserStore()
	if err != nil {
		log.Printf("[Server] CertOpenSystemStore failed: %v", err)
		return false
	}
	defer syscall.CertCloseStore(store, 0)

	var ctx *syscall.CertContext
	for {
		ctx, err = syscall.CertEnumCertificatesInStore(store, ctx)
		if err != nil || ctx == nil {
			break
		}
		encoded := unsafe.Slice(ctx.EncodedCert, int(ctx.Length))
		if bytes.Equal(encoded, cert.Raw) {
			return true
		}
	}
	return false
}

func currentThreadID() uint32 {
	r, _, _ := procGetCurrentThreadId.Call()
	return uint32(r)
}

func currentProcessID() uint32 {
	r, _, _ := procGetCurrentProcessId.Call()
	return uint32(r)
}

func otherProcessThreadIDs(exceptTID uint32) []uint32 {
	pid := currentProcessID()
	snap, _, _ := procCreateToolhelp32Snapshot.Call(uintptr(th32csSnapThread), 0)
	if snap == 0 || snap == ^uintptr(0) {
		return nil
	}
	defer procCloseHandle.Call(snap)

	var te threadEntry32
	te.Size = uint32(unsafe.Sizeof(te))
	var ids []uint32
	ok, _, _ := procThread32First.Call(snap, uintptr(unsafe.Pointer(&te)))
	for ok != 0 {
		if te.OwnerProcessID == pid && te.ThreadID != exceptTID {
			ids = append(ids, te.ThreadID)
		}
		ok, _, _ = procThread32Next.Call(snap, uintptr(unsafe.Pointer(&te)))
	}
	return ids
}

func suspendThreads(ids []uint32) {
	for _, id := range ids {
		h, _, _ := procOpenThread.Call(uintptr(threadSuspendResume), 0, uintptr(id))
		if h != 0 {
			procSuspendThread.Call(h)
			procCloseHandle.Call(h)
		}
	}
}

func resumeThreads(ids []uint32) {
	for _, id := range ids {
		h, _, _ := procOpenThread.Call(uintptr(threadSuspendResume), 0, uintptr(id))
		if h != 0 {
			procResumeThread.Call(h)
			procCloseHandle.Call(h)
		}
	}
}

func hardQuit(code int) {
	h, _, _ := procGetCurrentProcess.Call()
	procTerminateProcess.Call(h, uintptr(code))
	os.Exit(code)
}

func rawMessageBox(text, title *uint16, flags uint) int {
	ret, _, _ := procMessageBoxW.Call(
		0,
		uintptr(unsafe.Pointer(text)),
		uintptr(unsafe.Pointer(title)),
		uintptr(flags),
	)
	return int(ret)
}

func messageBox(text, title string, flags uint) int {
	tPtr, _ := syscall.UTF16PtrFromString(text)
	cPtr, _ := syscall.UTF16PtrFromString(title)
	return rawMessageBox(tPtr, cPtr, flags)
}

func isRunningUnderWine() bool {
	ntdll := syscall.NewLazyDLL("ntdll.dll")
	return ntdll.NewProc("wine_get_version").Find() == nil
}

func fatalCert(msg string, err error) {
	if err != nil {
		log.Printf("[Server] %s (%v)", msg, err)
	} else {
		log.Printf("[Server] %s", msg)
	}
	messageBox(msg, "Fatal Error", MB_ICONERROR|MB_TOPMOST|MB_SETFOREGROUND)
	hardQuit(1)
}
