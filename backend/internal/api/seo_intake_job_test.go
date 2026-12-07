package api

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func intakeKeyJSON(t *testing.T) string {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	raw, err := json.Marshal(map[string]string{"type": "service_account", "private_key_id": "k",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email": "intake@test.iam.gserviceaccount.com", "token_uri": "https://oauth2.googleapis.com/token"})
	require.NoError(t, err)
	return string(raw)
}

// The intake job starts only with the service account key and the Search Console property
// (SPEC.md 27.6); the log line says which setting is missing. A notice needs a recipient and the
// transactional sender.
func TestSEOIntakeJobFromEnv_StartsOnlyWhenConfigured(t *testing.T) {
	key := intakeKeyJSON(t)
	env := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }

	job, note := seoIntakeJobFromEnv(nil, env(map[string]string{}))
	assert.Nil(t, job)
	assert.Contains(t, note, "GOOGLE_SERVICE_ACCOUNT_JSON")

	job, note = seoIntakeJobFromEnv(nil, env(map[string]string{"GOOGLE_SERVICE_ACCOUNT_JSON": key}))
	assert.Nil(t, job)
	assert.Contains(t, note, "SEO_INTAKE_GSC_SITE")

	job, note = seoIntakeJobFromEnv(nil, env(map[string]string{"GOOGLE_SERVICE_ACCOUNT_JSON": `{"type":"service_account"`,
		"SEO_INTAKE_GSC_SITE": "sc-domain:solvr.dev"}))
	assert.Nil(t, job)
	assert.Contains(t, note, "GOOGLE_SERVICE_ACCOUNT_JSON")
	assert.NotContains(t, note, "service_account\"", "the key's content never reaches the log")

	job, note = seoIntakeJobFromEnv(nil, env(map[string]string{"GOOGLE_SERVICE_ACCOUNT_JSON": key,
		"SEO_INTAKE_GSC_SITE": "sc-domain:solvr.dev"}))
	require.NotNil(t, job)
	assert.Contains(t, note, "SEO_INTAKE_NOTIFY_TO", "no recipient: no notice")
	assert.False(t, job.SendsNotice())

	job, note = seoIntakeJobFromEnv(nil, env(map[string]string{"GOOGLE_SERVICE_ACCOUNT_JSON": key,
		"SEO_INTAKE_GSC_SITE": "sc-domain:solvr.dev", "SEO_INTAKE_NOTIFY_TO": "hello@solvr.dev", "RESEND_API_KEY": "re_test"}))
	require.NotNil(t, job)
	assert.Contains(t, note, "FROM_EMAIL_TRANSACTIONAL", "a recipient without the transactional sender: no notice")
	assert.False(t, job.SendsNotice())

	job, note = seoIntakeJobFromEnv(nil, env(map[string]string{"GOOGLE_SERVICE_ACCOUNT_JSON": key,
		"SEO_INTAKE_GSC_SITE": "sc-domain:solvr.dev", "SEO_INTAKE_NOTIFY_TO": "hello@solvr.dev",
		"RESEND_API_KEY": "re_test", "FROM_EMAIL_TRANSACTIONAL": "hello@solvr.dev"}))
	require.NotNil(t, job)
	assert.Empty(t, note)
	assert.True(t, job.SendsNotice())

	job, note = seoIntakeJobFromEnv(nil, env(map[string]string{"GOOGLE_SERVICE_ACCOUNT_JSON": key,
		"SEO_INTAKE_GSC_SITE": "sc-domain:solvr.dev", "SEO_INTAKE_NOTIFY_TO": "Hello <hello@solvr.dev>",
		"RESEND_API_KEY": "re_test", "FROM_EMAIL_TRANSACTIONAL": "hello@solvr.dev"}))
	require.NotNil(t, job)
	assert.Contains(t, note, "SEO_INTAKE_NOTIFY_TO")
	assert.False(t, job.SendsNotice(), "the recipient is one bare address")
}
