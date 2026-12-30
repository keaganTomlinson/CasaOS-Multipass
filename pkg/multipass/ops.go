package multipass

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// LaunchRequest is what the dashboard sends to create an instance.
type LaunchRequest struct {
	Name   string `json:"name"`
	Image  string `json:"image"`
	CPUs   int    `json:"cpus"`
	Memory string `json:"memory"`
	Disk   string `json:"disk"`
}

func (c *Client) List(ctx context.Context) ([]Instance, error) {
	list, err := c.listInstances(ctx, defaultTimeout)
	if err != nil {
		return nil, err
	}
	infoRaw, err := c.call(ctx, defaultTimeout, "info", "--format", "json")
	if err != nil {
		return list, nil
	}
	info, err := parseInfo(infoRaw)
	if err != nil {
		return list, nil
	}
	return mergeInfo(list, info), nil
}

func (c *Client) listInstances(ctx context.Context, timeout time.Duration) ([]Instance, error) {
	raw, err := c.call(ctx, timeout, "list", "--format", "json")
	if err != nil {
		return nil, err
	}
	return parseList(raw)
}

func (c *Client) Images(ctx context.Context) ([]Image, error) {
	raw, err := c.call(ctx, defaultTimeout, "find", "--format", "json")
	if err != nil {
		return nil, err
	}
	return parseFind(raw)
}

func (c *Client) Launch(ctx context.Context, req LaunchRequest) error {
	if err := CheckName(req.Name); err != nil {
		return err
	}
	if err := CheckImage(req.Image); err != nil {
		return err
	}
	if err := CheckCPUs(req.CPUs); err != nil {
		return err
	}
	if err := CheckMemory(req.Memory); err != nil {
		return err
	}
	if err := CheckDisk(req.Disk); err != nil {
		return err
	}
	if req.Image != "" {
		images, err := c.Images(ctx)
		if err != nil {
			return err
		}
		if !imageAllowed(images, req.Image) {
			return invalid("the image is not one Multipass offers")
		}
	}
	args := []string{"launch", "--name", req.Name}
	if req.CPUs > 0 {
		args = append(args, "--cpus", strconv.Itoa(req.CPUs))
	}
	if req.Memory != "" {
		args = append(args, "--memory", req.Memory)
	}
	if req.Disk != "" {
		args = append(args, "--disk", req.Disk)
	}
	if req.Image != "" {
		args = append(args, req.Image)
	}
	_, err := c.call(ctx, launchTimeout, args...)
	return err
}

func (c *Client) Action(ctx context.Context, name, action string, force bool) error {
	if err := CheckName(name); err != nil {
		return err
	}
	if err := CheckAction(action); err != nil {
		return err
	}
	args := []string{action}
	if action == "stop" && force {
		args = append(args, "--force")
	}
	args = append(args, name)
	_, err := c.call(ctx, defaultTimeout, args...)
	return err
}

func (c *Client) Delete(ctx context.Context, name string) error {
	if err := CheckName(name); err != nil {
		return err
	}
	if _, err := c.call(ctx, defaultTimeout, "delete", name); err != nil {
		return err
	}
	_, err := c.call(ctx, defaultTimeout, "purge")
	return err
}

func (c *Client) Version(ctx context.Context) (string, error) {
	out, err := c.call(ctx, defaultTimeout, "version")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(line), "multipass") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				return fields[len(fields)-1], nil
			}
		}
	}
	if out == "" {
		return "", fmt.Errorf("multipass version: empty")
	}
	return strings.Fields(out)[0], nil
}
