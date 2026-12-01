package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"awesomeProject/internal/app/ds"
	"awesomeProject/internal/app/repository"
	"awesomeProject/internal/app/serializer"
	"github.com/gin-gonic/gin"
)

type DatingMention struct {
	Dignitary  serializer.DignitarieListItemJSON `json:"dignitary"`
	YearOffset int                               `json:"year_offset"`
}

type EventDatingJSON struct {
	ds.EventDating
	CreatorLogin   string          `json:"creator_login"`
	ModeratorLogin string          `json:"moderator_login"`
	Dignitaries    []DatingMention `json:"dignitaries"`
}

type EventDatingID struct {
	ID uint `json:"id"`
}
type AddMentionBody struct {
	DignitaryID uint `json:"dignitary_id" binding:"required"`
}
type MentionOffsetBody struct {
	YearOffset *int `json:"year_offset" binding:"required,min=-100,max=100"`
}
type EditEventDatingBody struct {
	EventName string `json:"event_name"`
	Chronicle string `json:"chronicle"`
}
type ReviewEventDatingBody struct {
	Status string `json:"status" binding:"required,oneof=approved rejected"`
}

func (h *Handler) registerEventDatings(api *gin.RouterGroup) {
	api.GET("/event_datings/cart", h.WithOptionalAuth, h.GetEventDatingCart)
	api.POST("/dignitary_mentions", h.WithAuthCheck, h.AddDignitaryMention)
	datings := api.Group("/event_datings", h.WithAuthCheck)
	datings.GET("", h.ListEventDatings)
	datings.GET("/:id", h.GetEventDating)
	datings.PUT("/:id", h.EditEventDating)
	datings.DELETE("/:id", h.DeleteEventDating)
	datings.PUT("/:id/submit", h.SubmitEventDating)
	datings.PUT("/:id/review", h.ReviewEventDating)
	datings.PUT("/:id/dignitary_mentions/:dignitary_id", h.EditDignitaryMention)
	datings.DELETE("/:id/dignitary_mentions/:dignitary_id", h.DeleteDignitaryMention)
}

func (h *Handler) datingError(ctx *gin.Context, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, repository.ErrNotFound):
		h.errorJSON(ctx, http.StatusNotFound, "запись не найдена")
	case errors.Is(err, repository.ErrDatingState):
		h.errorJSON(ctx, http.StatusConflict, err.Error())
	case errors.Is(err, repository.ErrDatingRequired), errors.Is(err, repository.ErrDatingNoOverlap):
		h.errorJSON(ctx, http.StatusUnprocessableEntity, err.Error())
	default:
		h.internalError(ctx, err)
	}
	return true
}

func (h *Handler) datingUser(ctx *gin.Context) (ds.User, bool) {
	user, err := h.Repository.GetUserByID(currentUserID(ctx))
	return user, !h.datingError(ctx, err)
}

func datingJSON(dating ds.EventDating, userID uint) EventDatingJSON {
	response := EventDatingJSON{EventDating: dating, CreatorLogin: dating.Creator.Login, Dignitaries: make([]DatingMention, 0, len(dating.Mentions))}
	if dating.Moderator != nil {
		response.ModeratorLogin = dating.Moderator.Login
	}
	for _, mention := range dating.Mentions {
		response.Dignitaries = append(response.Dignitaries, DatingMention{Dignitary: serializer.DignitarieListToItem(mention.DignitarieList, userID), YearOffset: mention.YearOffset})
	}
	return response
}

// @Summary Добавить сановника в черновик датировки
// @ID addDignitaryMention
// @Tags EventDatings
// @Accept json
// @Produce json
// @Security ApiKeyAuth
// @Param body body AddMentionBody true "Запись сановника"
// @Success 200 {object} EventDatingID
// @Router /dignitary_mentions [post]
func (h *Handler) AddDignitaryMention(ctx *gin.Context) {
	var body AddMentionBody
	if ctx.ShouldBindJSON(&body) != nil {
		h.errorJSON(ctx, http.StatusBadRequest, "укажите dignitary_id")
		return
	}
	id, err := h.Repository.AddDignitaryMention(ctx.Request.Context(), currentUserID(ctx), body.DignitaryID)
	if !h.datingError(ctx, err) {
		ctx.JSON(http.StatusOK, EventDatingID{ID: id})
	}
}

// @Summary Открыть датировку по идентификатору
// @ID getEventDating
// @Tags EventDatings
// @Produce json
// @Security ApiKeyAuth
// @Param id path int true "ID датировки"
// @Success 200 {object} EventDatingJSON
// @Router /event_datings/{id} [get]
func (h *Handler) GetEventDating(ctx *gin.Context) {
	id, ok := h.parseID(ctx)
	if !ok {
		return
	}
	user, ok := h.datingUser(ctx)
	if !ok {
		return
	}
	dating, err := h.Repository.GetEventDating(ctx.Request.Context(), user, id)
	if !h.datingError(ctx, err) {
		ctx.JSON(http.StatusOK, datingJSON(dating, user.ID))
	}
}

// @Summary Список сформированных датировок
// @ID listEventDatings
// @Tags EventDatings
// @Produce json
// @Security ApiKeyAuth
// @Param from query string false "От даты включительно (ГГГГ-ММ-ДД)"
// @Param to query string false "До даты включительно (ГГГГ-ММ-ДД)"
// @Param status query string false "Статус" Enums(submitted,approved,rejected)
// @Param tz_offset query int false "Смещение пользователя от UTC в минутах"
// @Success 200 {array} EventDatingJSON
// @Router /event_datings [get]
func (h *Handler) ListEventDatings(ctx *gin.Context) {
	user, ok := h.datingUser(ctx)
	if !ok {
		return
	}
	offset, offsetErr := strconv.Atoi(ctx.DefaultQuery("tz_offset", "0"))
	zone := time.FixedZone("client", offset*60)
	from, fromErr := datingFilterDate(ctx.Query("from"), zone, false)
	until, untilErr := datingFilterDate(ctx.Query("to"), zone, true)
	status := ctx.Query("status")
	if offsetErr != nil || offset < -840 || offset > 840 || fromErr != nil || untilErr != nil ||
		(from != nil && until != nil && !from.Before(*until)) ||
		(status != "" && status != ds.DatingSubmitted && status != ds.DatingApproved && status != ds.DatingRejected) {
		h.errorJSON(ctx, http.StatusBadRequest, "проверьте диапазон дат, часовой пояс и статус")
		return
	}
	datings, err := h.Repository.ListEventDatings(ctx.Request.Context(), user, from, until, status)
	if h.datingError(ctx, err) {
		return
	}
	result := make([]EventDatingJSON, 0, len(datings))
	for _, dating := range datings {
		result = append(result, datingJSON(dating, user.ID))
	}
	ctx.JSON(http.StatusOK, result)
}

func datingFilterDate(value string, zone *time.Location, upper bool) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	date, err := time.ParseInLocation(dateLayout, value, zone)
	if err != nil {
		return nil, err
	}
	if upper {
		date = date.AddDate(0, 0, 1)
	}
	return &date, nil
}

// @Summary Сохранить название события и хронику
// @ID editEventDating
// @Tags EventDatings
// @Accept json
// @Security ApiKeyAuth
// @Param id path int true "ID датировки"
// @Param body body EditEventDatingBody true "Название и источник"
// @Success 204
// @Router /event_datings/{id} [put]
func (h *Handler) EditEventDating(ctx *gin.Context) {
	id, ok := h.parseID(ctx)
	if !ok {
		return
	}
	var body EditEventDatingBody
	if ctx.ShouldBindJSON(&body) != nil || utf8.RuneCountInString(body.EventName) > 200 || utf8.RuneCountInString(body.Chronicle) > 3000 {
		h.errorJSON(ctx, http.StatusBadRequest, "название до 200 символов, источник до 3000 символов")
		return
	}
	err := h.Repository.UpdateEventDating(ctx.Request.Context(), currentUserID(ctx), id, strings.TrimSpace(body.EventName), strings.TrimSpace(body.Chronicle))
	if !h.datingError(ctx, err) {
		ctx.Status(http.StatusNoContent)
	}
}

// @Summary Удалить черновик датировки
// @ID deleteEventDating
// @Tags EventDatings
// @Security ApiKeyAuth
// @Param id path int true "ID датировки"
// @Success 204
// @Router /event_datings/{id} [delete]
func (h *Handler) DeleteEventDating(ctx *gin.Context) {
	id, ok := h.parseID(ctx)
	if !ok {
		return
	}
	if !h.datingError(ctx, h.Repository.DeleteEventDating(ctx.Request.Context(), currentUserID(ctx), id)) {
		ctx.Status(http.StatusNoContent)
	}
}

// @Summary Сформировать датировку и рассчитать диапазон лет
// @ID submitEventDating
// @Tags EventDatings
// @Security ApiKeyAuth
// @Param id path int true "ID датировки"
// @Success 204
// @Router /event_datings/{id}/submit [put]
func (h *Handler) SubmitEventDating(ctx *gin.Context) {
	id, ok := h.parseID(ctx)
	if !ok {
		return
	}
	if !h.datingError(ctx, h.Repository.SubmitEventDating(ctx.Request.Context(), currentUserID(ctx), id)) {
		ctx.Status(http.StatusNoContent)
	}
}

// @Summary Завершить или отклонить датировку
// @ID reviewEventDating
// @Tags EventDatings
// @Accept json
// @Security ApiKeyAuth
// @Param id path int true "ID датировки"
// @Param body body ReviewEventDatingBody true "Решение модератора"
// @Success 204
// @Router /event_datings/{id}/review [put]
func (h *Handler) ReviewEventDating(ctx *gin.Context) {
	id, ok := h.parseID(ctx)
	if !ok {
		return
	}
	user, ok := h.datingUser(ctx)
	if !ok {
		return
	}
	if user.Role != ds.RoleModerator {
		h.errorJSON(ctx, http.StatusForbidden, "решение принимает модератор")
		return
	}
	var body ReviewEventDatingBody
	if ctx.ShouldBindJSON(&body) != nil {
		h.errorJSON(ctx, http.StatusBadRequest, "укажите approved или rejected")
		return
	}
	if !h.datingError(ctx, h.Repository.ReviewEventDating(ctx.Request.Context(), user.ID, id, body.Status)) {
		ctx.Status(http.StatusNoContent)
	}
}

// @Summary Указать смещение года упоминания
// @ID editDignitaryMention
// @Tags EventDatings
// @Accept json
// @Security ApiKeyAuth
// @Param id path int true "ID датировки"
// @Param dignitary_id path int true "ID сановника"
// @Param body body MentionOffsetBody true "Смещение в годах"
// @Success 204
// @Router /event_datings/{id}/dignitary_mentions/{dignitary_id} [put]
func (h *Handler) EditDignitaryMention(ctx *gin.Context) {
	var body MentionOffsetBody
	if ctx.ShouldBindJSON(&body) != nil {
		h.errorJSON(ctx, http.StatusBadRequest, "смещение должно быть от −100 до 100 лет")
		return
	}
	h.changeMention(ctx, body.YearOffset)
}

// @Summary Убрать сановника из черновика
// @ID deleteDignitaryMention
// @Tags EventDatings
// @Security ApiKeyAuth
// @Param id path int true "ID датировки"
// @Param dignitary_id path int true "ID сановника"
// @Success 204
// @Router /event_datings/{id}/dignitary_mentions/{dignitary_id} [delete]
func (h *Handler) DeleteDignitaryMention(ctx *gin.Context) { h.changeMention(ctx, nil) }

func (h *Handler) changeMention(ctx *gin.Context, offset *int) {
	id, ok := h.parseID(ctx)
	if !ok {
		return
	}
	dignitaryID, err := strconv.ParseUint(ctx.Param("dignitary_id"), 10, strconv.IntSize)
	if err != nil || dignitaryID == 0 {
		h.errorJSON(ctx, http.StatusBadRequest, "неверный ID сановника")
		return
	}
	err = h.Repository.ChangeDignitaryMention(ctx.Request.Context(), currentUserID(ctx), id, uint(dignitaryID), offset)
	if !h.datingError(ctx, err) {
		ctx.Status(http.StatusNoContent)
	}
}
