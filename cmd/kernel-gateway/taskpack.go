package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/policy"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
	"github.com/ai-development-kernel/ai-development-kernel/taskpack"
)

// taskpackEnvelopeOK writes the frozen {code,message,data} envelope.
func taskpackEnvelopeOK(writer http.ResponseWriter, data any) {
	writeJSON(writer, http.StatusOK, map[string]any{"code": 0, "message": "ok", "data": data})
}

func taskpackEnvelopeCreated(writer http.ResponseWriter, data any) {
	writeJSON(writer, http.StatusCreated, map[string]any{"code": 0, "message": "ok", "data": data})
}

func taskpackEnvelopeError(writer http.ResponseWriter, status, code int, message string) {
	writeJSON(writer, status, map[string]any{"code": code, "message": message, "data": nil})
}

// registerTaskPackRoutes wires the task-pack.v1 endpoints (contract §2).
// Write operations require authentication; the actor feeds envelope previews.
func registerTaskPackRoutes(
	mux *http.ServeMux,
	store *taskpack.Store,
	projectMapPath string,
	protectedActor func(func(http.ResponseWriter, *http.Request, policy.Actor)) http.HandlerFunc,
	protected func(http.HandlerFunc) http.HandlerFunc,
) {
	mux.HandleFunc("POST /v1/taskpack/generate", protectedActor(func(writer http.ResponseWriter, request *http.Request, _ policy.Actor) {
		var generateRequest taskpack.GenerateRequest
		if err := json.NewDecoder(request.Body).Decode(&generateRequest); err != nil {
			taskpackEnvelopeError(writer, http.StatusBadRequest, 40001, "invalid request body: "+err.Error())
			return
		}
		projectID := defaultProjectIDFromEnvironment()
		pack, err := taskpack.Generate(generateRequest, projectID)
		if err != nil {
			taskpackEnvelopeError(writer, http.StatusBadRequest, 40001, err.Error())
			return
		}
		saved, created, err := store.Save(pack, false)
		if err != nil {
			taskpackEnvelopeError(writer, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		if created {
			taskpackEnvelopeCreated(writer, saved)
			return
		}
		taskpackEnvelopeOK(writer, saved)
	}))

	mux.HandleFunc("GET /v1/taskpack", protected(func(writer http.ResponseWriter, request *http.Request) {
		keyword := request.URL.Query().Get("keyword")
		templateID := request.URL.Query().Get("templateId")
		limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
		offset, _ := strconv.Atoi(request.URL.Query().Get("offset"))
		items, total := store.List(keyword, templateID, limit, offset)
		taskpackEnvelopeOK(writer, map[string]any{
			"items": items,
			"page":  map[string]any{"total": total, "limit": limit, "offset": offset},
		})
	}))

	mux.HandleFunc("GET /v1/taskpack/{id}", protected(func(writer http.ResponseWriter, request *http.Request) {
		pack, err := store.Find(request.PathValue("id"))
		if err != nil {
			if errors.Is(err, taskpack.ErrPackNotFound) {
				taskpackEnvelopeError(writer, http.StatusNotFound, 40401, "task pack not found")
				return
			}
			taskpackEnvelopeError(writer, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		taskpackEnvelopeOK(writer, pack)
	}))

	mux.HandleFunc("PUT /v1/taskpack/{id}", protectedActor(func(writer http.ResponseWriter, request *http.Request, _ policy.Actor) {
		id := request.PathValue("id")
		var pack taskpack.TaskPack
		if err := json.NewDecoder(request.Body).Decode(&pack); err != nil {
			taskpackEnvelopeError(writer, http.StatusBadRequest, 40001, "invalid request body: "+err.Error())
			return
		}
		if pack.ID != "" && pack.ID != id {
			taskpackEnvelopeError(writer, http.StatusBadRequest, 40001, "id in body does not match path")
			return
		}
		existing, err := store.Find(id)
		if err != nil {
			taskpackEnvelopeError(writer, http.StatusNotFound, 40401, "task pack not found")
			return
		}
		pack.ID = id
		pack.Version = existing.Version
		pack.CreatedAt = existing.CreatedAt
		pack.UpdatedAt = time.Now().UTC()
		pack.Provenance.GeneratedBy = "manual"
		if err := taskpack.Validate(pack); err != nil {
			taskpackEnvelopeError(writer, http.StatusBadRequest, 40001, err.Error())
			return
		}
		if _, _, err := store.Save(pack, true); err != nil {
			taskpackEnvelopeError(writer, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		taskpackEnvelopeOK(writer, pack)
	}))

	mux.HandleFunc("GET /v1/taskpack/templates", protected(func(writer http.ResponseWriter, _ *http.Request) {
		templates := make([]map[string]any, 0)
		for _, candidate := range taskpack.Templates() {
			templates = append(templates, map[string]any{
				"templateId": candidate.ID,
				"summary":    candidate.Summary,
			})
		}
		taskpackEnvelopeOK(writer, map[string]any{"items": templates})
	}))

	mux.HandleFunc("GET /v1/taskpack/domain-map", protected(func(writer http.ResponseWriter, _ *http.Request) {
		project, err := projectmodel.Load(projectMapPath)
		if err != nil {
			taskpackEnvelopeError(writer, http.StatusInternalServerError, 50001, "load project map: "+err.Error())
			return
		}
		domainMap, err := taskpack.DomainMapFrom(&project)
		if err != nil {
			taskpackEnvelopeError(writer, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		taskpackEnvelopeOK(writer, domainMap)
	}))

	mux.HandleFunc("POST /v1/taskpack/complete", protectedActor(func(writer http.ResponseWriter, request *http.Request, actor policy.Actor) {
		var completeRequest taskpack.CompleteRequest
		if err := json.NewDecoder(request.Body).Decode(&completeRequest); err != nil {
			taskpackEnvelopeError(writer, http.StatusBadRequest, 40001, "invalid request body: "+err.Error())
			return
		}
		skeleton, err := taskpack.Complete(completeRequest, actor)
		if err != nil {
			taskpackEnvelopeError(writer, http.StatusBadRequest, 40001, err.Error())
			return
		}
		taskpackEnvelopeOK(writer, skeleton)
	}))

	mux.HandleFunc("POST /v1/taskpack/{id}/enqueue", protectedActor(func(writer http.ResponseWriter, request *http.Request, actor policy.Actor) {
		id := request.PathValue("id")
		pack, err := store.Find(id)
		if err != nil {
			taskpackEnvelopeError(writer, http.StatusNotFound, 40401, "task pack not found")
			return
		}
		var enqueueRequest taskpack.EnqueueRequest
		if request.ContentLength > 0 {
			if err := json.NewDecoder(request.Body).Decode(&enqueueRequest); err != nil {
				taskpackEnvelopeError(writer, http.StatusBadRequest, 40001, "invalid request body: "+err.Error())
				return
			}
		}
		envelope, err := taskpack.Enqueue(pack, enqueueRequest, actor)
		if err != nil {
			taskpackEnvelopeError(writer, http.StatusBadRequest, 40001, err.Error())
			return
		}
		taskpackEnvelopeOK(writer, map[string]any{
			"envelope": envelope,
			"note":     "envelope 预览：经 SDK 校验后进入审计链",
		})
	}))
}

func defaultProjectIDFromEnvironment() string {
	return strings.TrimSpace(envOr("AI_KERNEL_DEFAULT_PROJECT_ID", "ai-development-kernel"))
}

// envOr returns the environment value or the fallback.
func envOr(name, fallback string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	return value
}
