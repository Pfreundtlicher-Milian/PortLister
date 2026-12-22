package discovery

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Pfreundtlicher-Milian/PortLister/internal/model"
)

// proc encodes each address word in the host's native byte order.
func ParseTCP(r io.Reader, ipv6 bool, order binary.ByteOrder) ([]model.Service, error) {
	scanner := bufio.NewScanner(r)
	if !scanner.Scan() {
		return nil, fmt.Errorf("TCP-Tabelle ohne Kopfzeile")
	}
	var services []model.Service
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 {
			return nil, fmt.Errorf("ungueltige TCP-Tabellenzeile")
		}
		if fields[3] != "0A" {
			continue
		}
		addr, portHex, ok := strings.Cut(fields[1], ":")
		size := 4
		if ipv6 {
			size = 16
		}
		raw, err := hex.DecodeString(addr)
		if !ok || err != nil || len(raw) != size {
			return nil, fmt.Errorf("ungueltige TCP-Adresse %q", fields[1])
		}
		for i := 0; i < len(raw); i += 4 {
			binary.BigEndian.PutUint32(raw[i:i+4], order.Uint32(raw[i:i+4]))
		}
		port, err := strconv.ParseUint(portHex, 16, 16)
		if err != nil || port == 0 {
			return nil, fmt.Errorf("ungueltiger TCP-Port %q", portHex)
		}
		ip := net.IP(raw)
		if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsMulticast() {
			continue
		}
		services = append(services, model.Service{Address: ip.String(), Port: int(port), Source: "linux"})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return services, nil
}

func Linux(procRoot string) model.Result {
	result := model.Result{Source: "linux"}
	for _, name := range []string{"tcp", "tcp6"} {
		f, err := os.Open(filepath.Join(procRoot, name))
		if os.IsNotExist(err) && name == "tcp6" {
			continue
		}
		if err != nil {
			result.Err = fmt.Errorf("Linux-Listener lesen: %w", err)
			return result
		}
		services, err := ParseTCP(f, name == "tcp6", binary.NativeEndian)
		f.Close()
		if err != nil {
			result.Err = fmt.Errorf("%s: %w", name, err)
			return result
		}
		result.Services = append(result.Services, services...)
	}
	return result
}
