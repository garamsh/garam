package podguest

import (
	"bytes"
	"context"
	"fmt"
	"strconv"

	corev1 "k8s.io/api/core/v1"

	"github.com/garamsh/garam/bot/api/workspace/v1alpha1"
)

// The file helper's place in a workspace's Pod: an emptyDir volume at HelperDir that an init
// container of the helper's image fills, mounted read-only in the workspace container, so the
// workspace's image needs no shell and no cat.
const (
	HelperDir    = "/.garam-bot/bin"
	HelperPath   = HelperDir + "/workspacefile"
	HelperVolume = "helper"
)

// The exit codes of the file helper (cmd/workspacefile): a read of a path that holds no file, a write
// whose path passes through a link, a write the node's kernel cannot make without following one, and
// a bounded read of a file past its bound.
const (
	ExitFileNotFound = 3
	ExitLink         = 4
	ExitUnsupported  = 5
	ExitTooLarge     = 6
)

// HelperImageVolume is the volume that holds the helper of image, read-only, where a Pod may hold no init
// container: the image's root is HelperVolume's, so its /workspacefile is HelperPath. It is the same file
// HelperInit installs, with no container to start and none to refuse.
func HelperImageVolume(image string) corev1.Volume {
	return corev1.Volume{Name: HelperVolume, VolumeSource: corev1.VolumeSource{
		Image: &corev1.ImageVolumeSource{Reference: image, PullPolicy: corev1.PullIfNotPresent}}}
}

// HelperInit is the init container that installs the helper from image into HelperVolume, under
// securityContext.
func HelperInit(image string, securityContext *corev1.SecurityContext) corev1.Container {
	return corev1.Container{
		Name:            "helper",
		Image:           image,
		Command:         []string{"/workspacefile", "install", HelperDir},
		VolumeMounts:    []corev1.VolumeMount{{Name: HelperVolume, MountPath: HelperDir}},
		SecurityContext: securityContext,
	}
}

// ReadFile returns the file at path in pod, read by the helper (FILE-1, FILE-2). The caller has
// checked path and that the workspace runs.
func ReadFile(ctx context.Context, g Guest, pod, path string) ([]byte, error) {
	res, err := g.Exec(ctx, pod, []string{HelperPath, "read", path}, nil)
	if err != nil {
		return nil, err
	}
	switch res.ExitCode {
	case 0:
		return res.Stdout, nil
	case ExitFileNotFound:
		return nil, fmt.Errorf("%w: %s", v1alpha1.ErrFileNotFound, path)
	}

	return nil, fmt.Errorf("read %s: helper exit %d: %s", path, res.ExitCode, bytes.TrimSpace(res.Stderr))
}

// ReadFileBounded returns the file at path in pod, read by the helper through no link and at most
// limit bytes of it (READ-1). The caller has checked path, limit and that the workspace runs.
func ReadFileBounded(ctx context.Context, g Guest, pod, path string, limit int64) ([]byte, error) {
	res, err := g.Exec(ctx, pod, []string{HelperPath, "read", path, strconv.FormatInt(limit, 10)}, nil)
	if err != nil {
		return nil, err
	}
	switch res.ExitCode {
	case 0:
		return res.Stdout, nil
	case ExitFileNotFound:
		return nil, fmt.Errorf("%w: %s", v1alpha1.ErrFileNotFound, path)
	case ExitLink:
		return nil, fmt.Errorf("%w: %s passes through a symbolic link", v1alpha1.ErrInvalid, path)
	case ExitTooLarge:
		return nil, fmt.Errorf("%w: %s is past %d bytes", v1alpha1.ErrFileTooLarge, path, limit)
	case ExitUnsupported:
		return nil, fmt.Errorf("%w: read %s: %s", v1alpha1.ErrUnsupported, path, bytes.TrimSpace(res.Stderr))
	}

	return nil, fmt.Errorf("read %s: helper exit %d: %s", path, res.ExitCode, bytes.TrimSpace(res.Stderr))
}

// WriteFile replaces the file at path in pod with content, written by the helper, which follows no
// link (FILE-1, FILE-3). The caller has checked path and that the workspace runs.
func WriteFile(ctx context.Context, g Guest, pod, path string, content []byte) error {
	res, err := g.Exec(ctx, pod, []string{HelperPath, "write", path}, content)
	if err != nil {
		return err
	}
	switch res.ExitCode {
	case 0:
		return nil
	case ExitLink:
		return fmt.Errorf("%w: %s passes through a symbolic link", v1alpha1.ErrInvalid, path)
	case ExitUnsupported:
		return fmt.Errorf("%w: write %s: %s", v1alpha1.ErrUnsupported, path, bytes.TrimSpace(res.Stderr))
	}

	return fmt.Errorf("write %s: helper exit %d: %s", path, res.ExitCode, bytes.TrimSpace(res.Stderr))
}
