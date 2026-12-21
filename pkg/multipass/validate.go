package multipass

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Multipass: start with a letter, end with a letter or digit, letters, digits and hyphens.
var (
	namePattern  = regexp.MustCompile(`^[A-Za-z](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
	imagePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._+-]{0,63}$`)
	sizePattern  = regexp.MustCompile(`(?i)^([1-9][0-9]*)([KMGT]i?B?|B)?$`)
)

const (
	minCPUs      = 1
	maxCPUs      = 32
	minMemoryMiB = 256
	maxMemoryMiB = 64 * 1024
	minDiskMiB   = 1024
	maxDiskMiB   = 1024 * 1024
)

func ValidName(name string) bool {
	return namePattern.MatchString(name)
}

func ValidImage(image string) bool {
	return imagePattern.MatchString(image)
}

func CheckName(name string) error {
	if !ValidName(name) {
		return invalid("the instance name is not a Multipass name")
	}
	return nil
}

func CheckImage(image string) error {
	if image == "" {
		return nil
	}
	if !ValidImage(image) {
		return invalid("the image name is refused")
	}
	return nil
}

func CheckCPUs(cpus int) error {
	if cpus == 0 {
		return nil
	}
	if cpus < minCPUs || cpus > maxCPUs {
		return invalid(fmt.Sprintf("cpus must be %d to %d", minCPUs, maxCPUs))
	}
	return nil
}

func CheckMemory(size string) error {
	if size == "" {
		return nil
	}
	mib, err := sizeMiB(size)
	if err != nil {
		return invalid("the memory size is refused")
	}
	if mib < minMemoryMiB || mib > maxMemoryMiB {
		return invalid(fmt.Sprintf("memory must be %d MiB to %d MiB", minMemoryMiB, maxMemoryMiB))
	}
	return nil
}

func CheckDisk(size string) error {
	if size == "" {
		return nil
	}
	mib, err := sizeMiB(size)
	if err != nil {
		return invalid("the disk size is refused")
	}
	if mib < minDiskMiB || mib > maxDiskMiB {
		return invalid(fmt.Sprintf("disk must be %d MiB to %d MiB", minDiskMiB, maxDiskMiB))
	}
	return nil
}

func sizeMiB(size string) (int64, error) {
	size = strings.TrimSpace(size)
	m := sizePattern.FindStringSubmatch(size)
	if m == nil {
		return 0, fmt.Errorf("bad size")
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, err
	}
	unit := strings.ToUpper(m[2])
	unit = strings.TrimSuffix(unit, "B")
	unit = strings.TrimSuffix(unit, "I")
	switch unit {
	case "":
		// bare number: Multipass reads it as bytes when large, but the dashboard sends 1G-style sizes.
		// Treat a bare number as GiB only if small? Safer: require a unit, except we accept bytes if huge.
		if n >= minMemoryMiB*1024*1024 {
			return n / (1024 * 1024), nil
		}
		return 0, fmt.Errorf("size needs a unit")
	case "K":
		return n / 1024, nil
	case "M":
		return n, nil
	case "G":
		return n * 1024, nil
	case "T":
		return n * 1024 * 1024, nil
	case "B":
		return n / (1024 * 1024), nil
	default:
		return 0, fmt.Errorf("bad unit")
	}
}

func CheckAction(action string) error {
	switch action {
	case "start", "stop", "restart", "suspend":
		return nil
	}
	return invalid("the action is refused")
}
