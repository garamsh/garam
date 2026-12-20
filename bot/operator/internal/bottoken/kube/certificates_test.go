package kube_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/garamsh/garam/bot/operator/internal/bottoken/kube"
	"github.com/garamsh/garam/bot/operator/internal/certificate"
)

const certificateSecret = "garam-connector-bot-token"

// The serving certificate and its key are kept in the Secret the chart made empty, and read again as they were
// written, a replaced one in the place of the first.
func TestCertificates_KeepsTheCertificateAndItsKeyInTheSecret(t *testing.T) {
	namespace := newNamespace(t)
	_, err := clientset.CoreV1().Secrets(namespace).Create(t.Context(),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: certificateSecret}}, metav1.CreateOptions{})
	require.NoError(t, err)
	store := kube.Certificates{Kube: clientset, Namespace: namespace, Name: certificateSecret}

	none, err := store.Load(t.Context())
	require.NoError(t, err)
	assert.Nil(t, none, "the chart's empty Secret holds none")

	for _, name := range []string{"first", "second"} {
		issued, err := certificate.Issue("garam-connector bot token", []string{"garam-connector.garam.svc"},
			time.Now(), time.Hour)
		require.NoError(t, err)
		require.NoError(t, store.Save(t.Context(), issued), name)
		read, err := store.Load(t.Context())
		require.NoError(t, err, name)
		require.NotNil(t, read, name)
		assert.Equal(t, issued.Certificate, read.Certificate, "the %s certificate is read again", name)
	}
}

func TestCertificates_RefusesWhatItCannotRead(t *testing.T) {
	namespace := newNamespace(t)
	store := kube.Certificates{Kube: clientset, Namespace: namespace, Name: certificateSecret}

	_, err := store.Load(t.Context())
	assert.Error(t, err, "no Secret: the chart did not make it")
	assert.Error(t, store.Save(t.Context(), nil), "no certificate to keep")

	_, err = clientset.CoreV1().Secrets(namespace).Create(t.Context(), &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: certificateSecret},
		Data:       map[string][]byte{"tls.crt": []byte("not a certificate"), "tls.key": []byte("nor a key")},
	}, metav1.CreateOptions{})
	require.NoError(t, err)
	_, err = store.Load(t.Context())
	assert.ErrorContains(t, err, certificateSecret, "a Secret that holds no certificate")
}
