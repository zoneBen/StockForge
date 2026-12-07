package licensekit

import (
	"encoding/hex"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/emmansun/gmsm/sm3"
)

// ProfileComponent is one observed hardware component.
type ProfileComponent struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Profile is the machine profile exported to the issuer and passed to the
// Sigil core. The JSON shape matches Sigil's profile.json.
type Profile struct {
	MachineID   string             `json:"machine_id"`
	OS          string             `json:"os"`
	Arch        string             `json:"arch"`
	CollectedAt int64              `json:"collected_at"`
	Components  []ProfileComponent `json:"components"`
}

// NormalizedComponents returns the lowercase (kind, value) set used by
// flexible binding.
func (p Profile) NormalizedComponents() map[[2]string]struct{} {
	out := make(map[[2]string]struct{}, len(p.Components))
	for _, component := range p.Components {
		out[[2]string{
			strings.ToLower(strings.TrimSpace(component.Kind)),
			strings.ToLower(strings.TrimSpace(component.Value)),
		}] = struct{}{}
	}
	return out
}

// CollectProfile collects the current machine profile. The machine id is
// derived from the platform machine GUID, OS and architecture using Sigil's
// domain separation, so it is stable across restarts.
func CollectProfile() (Profile, error) {
	guid := platformMachineGUID()
	guid = strings.TrimSpace(strings.ToLower(guid))
	hostname, _ := os.Hostname()
	if guid == "" {
		// Fall back to the hostname. This is less stable than a platform GUID
		// but still deterministic.
		guid = strings.TrimSpace(strings.ToLower(hostname))
	}
	if guid == "" {
		guid = "unknown"
	}

	osName := sigilOS()
	arch := sigilArch()
	cores := runtime.NumCPU()

	machineID := machineID(guid, osName, arch, cores)
	components := []ProfileComponent{{Kind: "machine_id", Value: machineID}}

	if cpu := normalizeCPU(platformCPUBrand()); cpu != "" {
		components = append(components, ProfileComponent{Kind: "cpu", Value: componentValue("cpu", cpu)})
	}
	if mac := firstMAC(); mac != "" {
		components = append(components, ProfileComponent{Kind: "mac", Value: componentValue("mac", mac)})
	}

	return Profile{
		MachineID:   machineID,
		OS:          osName,
		Arch:        arch,
		CollectedAt: time.Now().UTC().Unix(),
		Components:  components,
	}, nil
}

// MachineCode is the human-readable machine code shown in the UI.
func (p Profile) MachineCode() string {
	return p.MachineID
}

func machineID(guid, osName, arch string, cores int) string {
	h := sm3.New()
	parts := []string{"sigil-machine-v1", osName, guid, arch, strconv.Itoa(cores)}
	for index, part := range parts {
		if index > 0 {
			_, _ = h.Write([]byte{0})
		}
		_, _ = h.Write([]byte(part))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func componentValue(kind, raw string) string {
	h := sm3.New()
	_, _ = h.Write([]byte("sigil-comp-v1"))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(kind))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strings.ToLower(strings.TrimSpace(raw))))
	return hex.EncodeToString(h.Sum(nil))
}

func normalizeCPU(raw string) string {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(raw)))
	return strings.Join(fields, " ")
}

func sigilOS() string {
	switch runtime.GOOS {
	case "windows":
		return "windows"
	case "linux":
		return "linux"
	case "darwin":
		return "macos"
	default:
		return "other"
	}
}

func sigilArch() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "386":
		return "x86"
	case "arm64":
		return "aarch64"
	case "arm":
		return "armv7"
	default:
		return "other"
	}
}

func firstMAC() string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagLoopback != 0 || len(iface.HardwareAddr) < 6 {
			continue
		}
		address := iface.HardwareAddr.String()
		if address == "" || address == "00:00:00:00:00:00" {
			continue
		}
		return strings.ToLower(address)
	}
	return ""
}
