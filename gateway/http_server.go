package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	artifactsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
	buildv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/api/v1"
	flashv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/flashing/api/v1"
	envv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	projectv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/api/v1"
	secretsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	catalogv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/api/v1"
	sessionv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/target_session/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
)

type Services struct {
	Secrets   secretsv1.Service
	Env       envv1.Service
	Catalog   catalogv1.Service
	Project   projectv1.Service
	Build     buildv1.Service
	Artifacts artifactsv1.Service
	Session   sessionv1.Service
	Flashing  flashv1.Service
	Bus       events.Subscriber
}

func NewHTTPHandler(s Services) http.Handler {
	mux := http.NewServeMux()

	// Secrets Vault (Metadata & Encrypted Write-Only Storage)
	mux.HandleFunc("GET /api/v1/secrets", func(w http.ResponseWriter, r *http.Request) {
		refs, err := s.Secrets.ListSecretRefs(r.Context())
		if err == nil && refs == nil {
			refs = []secretsv1.SecretMetadata{}
		}
		writeJSON(w, refs, err)
	})

	mux.HandleFunc("POST /api/v1/secrets", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Ref   secretsv1.SecretRef  `json:"ref"`
			Kind  secretsv1.SecretKind `json:"kind"`
			Label string               `json:"label"`
			Value string               `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		meta, err := s.Secrets.StoreSecret(r.Context(), secretsv1.StoreSecretCmd{
			Ref:   body.Ref,
			Kind:  body.Kind,
			Label: body.Label,
			Value: []byte(body.Value),
		})
		writeJSON(w, meta, err)
	})

	mux.HandleFunc("DELETE /api/v1/secrets", func(w http.ResponseWriter, r *http.Request) {
		ref := secretsv1.SecretRef(r.URL.Query().Get("ref"))
		if ref == "" {
			http.Error(w, "query parameter 'ref' is required", http.StatusBadRequest)
			return
		}
		err := s.Secrets.DeleteSecret(r.Context(), ref)
		writeJSON(w, map[string]bool{"deleted": err == nil}, err)
	})

	// Catalog & Environment Probes
	mux.HandleFunc("GET /api/v1/boards", func(w http.ResponseWriter, r *http.Request) {
		boards, err := s.Catalog.ListBoards(r.Context())
		writeJSON(w, boards, err)
	})

	mux.HandleFunc("GET /api/v1/plugins", func(w http.ResponseWriter, r *http.Request) {
		plugins, err := s.Catalog.ListStackPlugins(r.Context())
		writeJSON(w, plugins, err)
	})

	mux.HandleFunc("GET /api/v1/hosts", func(w http.ResponseWriter, r *http.Request) {
		hosts, err := s.Env.ListHosts(r.Context())
		writeJSON(w, hosts, err)
	})

	mux.HandleFunc("POST /api/v1/hosts", func(w http.ResponseWriter, r *http.Request) {
		var cmd envv1.RegisterHostCmd
		if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		res, err := s.Env.RegisterHost(r.Context(), cmd)
		writeJSON(w, res, err)
	})

	mux.HandleFunc("GET /api/v1/environment/probe", func(w http.ResponseWriter, r *http.Request) {
		hostID := r.URL.Query().Get("host_id")
		if hostID == "" {
			hostID = "localhost"
		}

		rep, err := s.Env.ProbeEnvironment(r.Context(), hostID)
		writeJSON(w, rep, err)
	})

	// Projects & Builds
	mux.HandleFunc("GET /api/v1/projects", func(w http.ResponseWriter, r *http.Request) {
		profs, err := s.Project.ListProjectProfiles(r.Context())
		if err == nil && profs == nil {
			profs = []projectv1.ProjectProfile{}
		}
		writeJSON(w, profs, err)
	})

	mux.HandleFunc("POST /api/v1/projects", func(w http.ResponseWriter, r *http.Request) {
		var prof projectv1.ProjectProfile
		if err := json.NewDecoder(r.Body).Decode(&prof); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		saved, err := s.Project.SaveProjectProfile(r.Context(), prof)
		writeJSON(w, saved, err)
	})

	mux.HandleFunc("POST /api/v1/builds", func(w http.ResponseWriter, r *http.Request) {
		var cmd buildv1.StartBuildCmd
		if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		job, err := s.Build.StartBuild(r.Context(), cmd)
		writeJSON(w, job, err)
	})

	mux.HandleFunc("GET /api/v1/builds/{id}", func(w http.ResponseWriter, r *http.Request) {
		job, err := s.Build.GetBuildJob(r.Context(), r.PathValue("id"))
		writeJSON(w, job, err)
	})

	// Live Event Stream (Server-Sent Events for Build Logs & Session Output)
	mux.HandleFunc("GET /api/v1/events/stream", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		msgCh := make(chan events.DomainEvent, 64)

		topics := []string{
			"BuildLogChunk",
			"BuildCompleted",
			"BuildFailed",
			"SessionOutputChunk",
			"SessionClosed",
			"FlashProgress",
			"FlashCompleted",
		}

		var unsubs []func()

		for _, t := range topics {
			u, _ := s.Bus.Subscribe(t, func(_ context.Context, evt events.DomainEvent) error {
				select {
				case msgCh <- evt:
				default:
				}
				return nil
			})

			unsubs = append(unsubs, u)
		}

		defer func() {
			for _, u := range unsubs {
				u()
			}
		}()

		for {
			select {
			case <-r.Context().Done():
				return

			case evt := <-msgCh:
				raw, _ := json.Marshal(evt)
				_, _ = w.Write([]byte("data: " + string(raw) + "\n\n"))
				flusher.Flush()
			}
		}
	})

	// Artifacts, Sessions & Flashing
	mux.HandleFunc("GET /api/v1/artifacts", func(w http.ResponseWriter, r *http.Request) {
		items, err := s.Artifacts.ListArtifacts(r.Context())
		writeJSON(w, items, err)
	})

	// Binary Artifact Download
	mux.HandleFunc("GET /api/v1/artifacts/{id}/download", func(w http.ResponseWriter, r *http.Request) {
		rc, manifest, err := s.Artifacts.OpenArtifactBinary(
			r.Context(),
			r.PathValue("id"),
		)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		defer rc.Close()

		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set(
			"Content-Disposition",
			fmt.Sprintf("attachment; filename=%q", manifest.FileName),
		)
		w.Header().Set("X-Artifact-SHA256", manifest.SHA256)

		_, _ = io.Copy(w, rc)
	})

	// Detect locally connected serial devices.
	mux.HandleFunc("GET /api/v1/sessions/serial-ports", func(w http.ResponseWriter, r *http.Request) {
		ports, err := s.Session.ListSerialPorts(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}

		if ports == nil {
			ports = []string{}
		}

		writeJSON(w, ports, nil)
	})

	mux.HandleFunc("POST /api/v1/sessions", func(w http.ResponseWriter, r *http.Request) {
		var conn sessionv1.TargetConnection
		if err := json.NewDecoder(r.Body).Decode(&conn); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		sess, err := s.Session.StartSession(r.Context(), conn)
		writeJSON(w, sess, err)
	})

	mux.HandleFunc("POST /api/v1/sessions/{id}/input", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Data string `json:"data"`
		}

		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		err := s.Session.WriteSessionInput(
			r.Context(),
			r.PathValue("id"),
			[]byte(body.Data),
		)

		writeJSON(w, map[string]bool{"ok": err == nil}, err)
	})

	mux.HandleFunc("DELETE /api/v1/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		err := s.Session.StopSession(r.Context(), r.PathValue("id"))
		writeJSON(w, map[string]bool{"stopped": err == nil}, err)
	})

	mux.HandleFunc("POST /api/v1/flashing", func(w http.ResponseWriter, r *http.Request) {
		var cmd flashv1.StartFlashCmd
		if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		job, err := s.Flashing.StartFlashJob(r.Context(), cmd)
		writeJSON(w, job, err)
	})

	return corsMiddleware(mux)
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, data any, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(data)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	http.Error(w, err.Error(), status)
}