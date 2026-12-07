package api

import (
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/fcavalcantirj/solvr/internal/api/handlers"
	"github.com/fcavalcantirj/solvr/internal/db"
	"github.com/fcavalcantirj/solvr/internal/jobs"
	"github.com/fcavalcantirj/solvr/internal/services"
)

// mountSEOReportRoutes mounts lane C's operator SEO baseline (task idx 85). Operator-only,
// like every /admin route. Kept out of router.go, which is already over the size limit.
func mountSEOReportRoutes(r chi.Router, pool *db.Pool, operatorOnly func(http.Handler) http.Handler) {
	if pool == nil {
		return
	}
	h := handlers.NewSEOBaselineHandler(db.NewSEOBaselineRepository(pool))
	r.With(operatorOnly).Get("/admin/seo/baseline", h.GetBaseline)
	// The weekly SEO intake's runs (Release B3, SPEC.md 27.6); the job itself starts in main.
	intake := handlers.NewSEOIntakeHandler(db.NewSEOIntakeRepository(pool))
	r.With(operatorOnly).Get("/admin/seo/intake", intake.GetIntake)
}

// NewSEOIntakeJob builds the weekly SEO intake job (SPEC.md 27.6, Release B3) for main. It is nil
// without a database, GOOGLE_SERVICE_ACCOUNT_JSON or SEO_INTAKE_GSC_SITE; note says which setting
// is missing or why no notice is sent, for the log.
func NewSEOIntakeJob(pool *db.Pool) (job *jobs.SEOIntakeJob, note string) {
	if pool == nil {
		return nil, "no database"
	}
	return seoIntakeJobFromEnv(db.NewSEOIntakeRepository(pool), os.Getenv)
}

func seoIntakeJobFromEnv(store jobs.SEOIntakeStore, getenv func(string) string) (job *jobs.SEOIntakeJob, note string) {
	key := strings.TrimSpace(getenv("GOOGLE_SERVICE_ACCOUNT_JSON"))
	if key == "" {
		return nil, "GOOGLE_SERVICE_ACCOUNT_JSON is not set"
	}
	site := strings.TrimSpace(getenv("SEO_INTAKE_GSC_SITE"))
	if site == "" {
		return nil, "SEO_INTAKE_GSC_SITE is not set"
	}
	google, err := services.NewGoogleSearchData([]byte(key), site, strings.TrimSpace(getenv("SEO_INTAKE_GA4_PROPERTY")))
	if err != nil {
		// The error names the key's type or a parse failure, never its content.
		return nil, "GOOGLE_SERVICE_ACCOUNT_JSON is not a usable service account key"
	}
	to := strings.TrimSpace(getenv("SEO_INTAKE_NOTIFY_TO"))
	var mailer jobs.IntakeMailer
	switch {
	case to == "":
		note = "SEO_INTAKE_NOTIFY_TO is not set: the intake sends no notice"
	case !handlers.IsBareAddress(to):
		note, to = "SEO_INTAKE_NOTIFY_TO is not one bare address: the intake sends no notice", ""
	default:
		if _, notice, missing := emailSendersFromEnv(getenv); notice != nil {
			mailer = notice
		} else {
			note, to = "the intake sends no notice: "+missing, ""
		}
	}
	return jobs.NewSEOIntakeJob(store, google, mailer, to), note
}
