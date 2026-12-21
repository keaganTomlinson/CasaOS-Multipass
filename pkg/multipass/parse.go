package multipass

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Instance is one Multipass VM as the dashboard lists it.
type Instance struct {
	Name     string   `json:"name"`
	State    string   `json:"state"`
	IPv4     []string `json:"ipv4"`
	Release  string   `json:"release"`
	CPUs     int      `json:"cpus,omitempty"`
	Memory   string   `json:"memory,omitempty"`
	Disk     string   `json:"disk,omitempty"`
	DiskUsed string   `json:"disk_used,omitempty"`
}

// Image is one image `multipass find` offers.
type Image struct {
	Name        string   `json:"name"`
	Aliases     []string `json:"aliases"`
	Release     string   `json:"release"`
	OS          string   `json:"os,omitempty"`
	Remote      string   `json:"remote,omitempty"`
	Description string   `json:"description,omitempty"`
}

type listJSON struct {
	List []struct {
		Name    string   `json:"name"`
		State   string   `json:"state"`
		IPv4    []string `json:"ipv4"`
		Release string   `json:"release"`
	} `json:"list"`
}

type infoJSON struct {
	Errors []any                       `json:"errors"`
	Info   map[string]infoInstanceJSON `json:"info"`
}

type infoInstanceJSON struct {
	State    string          `json:"state"`
	IPv4     []string        `json:"ipv4"`
	Release  string          `json:"release"`
	CPUCount json.RawMessage `json:"cpu_count"`
	Memory   memoryJSON      `json:"memory"`
	Disks    json.RawMessage `json:"disks"`
}

type memoryJSON struct {
	Usage json.RawMessage `json:"usage"`
	Total json.RawMessage `json:"total"`
}

type findJSON struct {
	Errors []any                    `json:"errors"`
	Images map[string]findImageJSON `json:"images"`
}

type findImageJSON struct {
	Aliases         []string `json:"aliases"`
	OS              string   `json:"os"`
	Release         string   `json:"release"`
	ReleaseTitle    string   `json:"release_title"`
	ReleaseCodename string   `json:"release_codename"`
	Remote          string   `json:"remote"`
}

func parseList(raw string) ([]Instance, error) {
	var parsed listJSON
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, fmt.Errorf("multipass list: %w", err)
	}
	out := make([]Instance, 0, len(parsed.List))
	for _, item := range parsed.List {
		out = append(out, Instance{
			Name:    item.Name,
			State:   item.State,
			IPv4:    cleanIPs(item.IPv4),
			Release: item.Release,
		})
	}
	return out, nil
}

func parseInfo(raw string) (map[string]Instance, error) {
	var parsed infoJSON
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, fmt.Errorf("multipass info: %w", err)
	}
	out := make(map[string]Instance, len(parsed.Info))
	for name, item := range parsed.Info {
		inst := Instance{
			Name:    name,
			State:   item.State,
			IPv4:    cleanIPs(item.IPv4),
			Release: item.Release,
			CPUs:    atoiRaw(item.CPUCount),
			Memory:  formatBytes(rawInt(item.Memory.Total)),
		}
		used, total := parseDisks(item.Disks)
		inst.DiskUsed = formatBytes(used)
		inst.Disk = formatBytes(total)
		out[name] = inst
	}
	return out, nil
}

func parseFind(raw string) ([]Image, error) {
	var parsed findJSON
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, fmt.Errorf("multipass find: %w", err)
	}
	out := make([]Image, 0, len(parsed.Images))
	for name, item := range parsed.Images {
		desc := item.ReleaseTitle
		if desc == "" {
			desc = item.Release
		}
		out = append(out, Image{
			Name:        name,
			Aliases:     item.Aliases,
			Release:     item.Release,
			OS:          item.OS,
			Remote:      item.Remote,
			Description: desc,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func mergeInfo(list []Instance, info map[string]Instance) []Instance {
	out := make([]Instance, 0, len(list))
	for _, item := range list {
		if extra, ok := info[item.Name]; ok {
			if extra.State != "" {
				item.State = extra.State
			}
			if len(extra.IPv4) > 0 {
				item.IPv4 = extra.IPv4
			}
			if extra.Release != "" {
				item.Release = extra.Release
			}
			item.CPUs = extra.CPUs
			item.Memory = extra.Memory
			item.Disk = extra.Disk
			item.DiskUsed = extra.DiskUsed
		}
		out = append(out, item)
	}
	return out
}

func cleanIPs(in []string) []string {
	out := make([]string, 0, len(in))
	for _, ip := range in {
		ip = strings.TrimSpace(ip)
		if ip != "" {
			out = append(out, ip)
		}
	}
	return out
}

func parseDisks(raw json.RawMessage) (used, total int64) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, 0
	}
	var asMap map[string]struct {
		Used  json.RawMessage `json:"used"`
		Total json.RawMessage `json:"total"`
	}
	if err := json.Unmarshal(raw, &asMap); err == nil {
		for _, disk := range asMap {
			used += rawInt(disk.Used)
			total += rawInt(disk.Total)
		}
		return used, total
	}
	var asList []map[string]struct {
		Used  json.RawMessage `json:"used"`
		Total json.RawMessage `json:"total"`
	}
	if err := json.Unmarshal(raw, &asList); err == nil {
		for _, entry := range asList {
			for _, disk := range entry {
				used += rawInt(disk.Used)
				total += rawInt(disk.Total)
			}
		}
	}
	return used, total
}

func atoiRaw(raw json.RawMessage) int {
	return int(rawInt(raw))
}

func rawInt(raw json.RawMessage) int64 {
	if len(raw) == 0 || string(raw) == "null" {
		return 0
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		return n
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		s = strings.TrimSpace(s)
		if v, err := strconv.ParseInt(s, 10, 64); err == nil {
			return v
		}
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return int64(f)
	}
	return 0
}

func formatBytes(n int64) string {
	if n <= 0 {
		return ""
	}
	const (
		kib = 1024
		mib = 1024 * kib
		gib = 1024 * mib
	)
	switch {
	case n >= gib && n%gib == 0:
		return fmt.Sprintf("%dGiB", n/gib)
	case n >= gib:
		return fmt.Sprintf("%.1fGiB", float64(n)/float64(gib))
	case n >= mib:
		return fmt.Sprintf("%dMiB", n/mib)
	default:
		return fmt.Sprintf("%dKiB", n/kib)
	}
}

func imageAllowed(images []Image, name string) bool {
	if name == "" {
		return true
	}
	for _, image := range images {
		if image.Name == name {
			return true
		}
		for _, alias := range image.Aliases {
			if alias == name {
				return true
			}
		}
	}
	return false
}
