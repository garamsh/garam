package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// notary is Apple's notary service, over its web API.
type notary struct {
	api    string
	upload func(bucket, object string) (string, error)
	client *http.Client
	signer signer
	now    func() time.Time
	pause  time.Duration
	out    io.Writer
}

type submission struct {
	Data struct {
		ID         string `json:"id"`
		Attributes struct {
			AccessKey    string `json:"awsAccessKeyId"`
			SecretKey    string `json:"awsSecretAccessKey"`
			SessionToken string `json:"awsSessionToken"`
			Bucket       string `json:"bucket"`
			Object       string `json:"object"`
			Status       string `json:"status"`
			LogURL       string `json:"developerLogUrl"`
		} `json:"attributes"`
	} `json:"data"`
}

func (n *notary) notarize(ctx context.Context, dmg string) error {
	id, err := n.submit(ctx, dmg)
	if err != nil {
		return err
	}
	return n.await(ctx, id)
}

// submit opens a submission for the image and uploads it.
func (n *notary) submit(ctx context.Context, dmg string) (string, error) {
	image, err := os.ReadFile(dmg)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(image)
	digest := hex.EncodeToString(sum[:])

	var started submission
	body, err := json.Marshal(map[string]string{"sha256": digest, "submissionName": filepath.Base(dmg)})
	if err != nil {
		return "", err
	}
	if err := n.call(ctx, http.MethodPost, "/submissions", body, &started); err != nil {
		return "", err
	}
	id := started.Data.ID
	_, _ = fmt.Fprintf(n.out, "submission %s, of a file of SHA-256 %s\n", id, digest)

	to := started.Data.Attributes
	address, err := n.upload(to.Bucket, to.Object)
	if err != nil {
		return "", err
	}
	if err := n.put(ctx, address, image, digest, credentials{to.AccessKey, to.SecretKey, to.SessionToken}); err != nil {
		return "", err
	}
	_, _ = fmt.Fprintln(n.out, "uploaded")
	return id, nil
}

// await waits for Apple's answer to a submission, which it keeps under
// its ID whether or not anyone is waiting.
func (n *notary) await(ctx context.Context, id string) error {
	_, _ = fmt.Fprintln(n.out, "waiting for Apple")
	status, err := n.wait(ctx, id)
	if err != nil {
		return err
	}
	// The log carries warnings where the image is accepted too.
	if err := n.log(ctx, id); err != nil {
		_, _ = fmt.Fprintln(n.out, "the log could not be read:", err)
	}
	if status != "Accepted" {
		return fmt.Errorf("apple answered %q", status)
	}
	_, _ = fmt.Fprintln(n.out, "Accepted")
	return nil
}

// statusTries is how many asks in a row may fail before the wait ends.
const statusTries = 5

func (n *notary) wait(ctx context.Context, id string) (string, error) {
	failed := 0
	for {
		var asked submission
		err := n.call(ctx, http.MethodGet, "/submissions/"+url.PathEscape(id), nil, &asked)
		if err != nil {
			failed++
			if failed == statusTries {
				return "", fmt.Errorf("submission %s: %w; wait for it again with -id %s", id, err, id)
			}
		} else if status := asked.Data.Attributes.Status; status != "In Progress" {
			return status, nil
		} else {
			failed = 0
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("submission %s is still in progress: %w; wait for it again with -id %s", id, ctx.Err(), id)
		case <-time.After(n.pause):
		}
	}
}

func (n *notary) log(ctx context.Context, id string) error {
	var asked submission
	if err := n.call(ctx, http.MethodGet, "/submissions/"+url.PathEscape(id)+"/logs", nil, &asked); err != nil {
		return err
	}
	// The address is signed in itself: it is given no token.
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, asked.Data.Attributes.LogURL, nil)
	if err != nil {
		return fmt.Errorf("apple gave no address for the log")
	}
	response, err := n.client.Do(request)
	if err != nil {
		return fmt.Errorf("the log's address did not answer")
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the log's address answered %d", response.StatusCode)
	}
	_, err = io.Copy(n.out, io.LimitReader(response.Body, 1<<20))
	_, _ = fmt.Fprintln(n.out)
	return err
}

// call asks the service, with a token of its own for every request.
func (n *notary) call(ctx context.Context, method, path string, body []byte, into any) error {
	request, err := http.NewRequestWithContext(ctx, method, n.api+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	token, err := n.signer.token(n.now())
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := n.client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s %s answered %d", method, path, response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(into)
}
