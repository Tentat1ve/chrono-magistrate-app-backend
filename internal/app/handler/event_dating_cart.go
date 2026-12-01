package handler

import (
	"net/http"
	"regexp"

	"github.com/gin-gonic/gin"
)

var clipCaptionPattern = regexp.MustCompile(`^[A-Za-z0-9 ,.'()/-]{50,100}$`)

type EventDatingCart struct {
	EventDatingID *uint `json:"event_dating_id"`
	Count         int   `json:"count"`
}

// GetEventDatingCart godoc
// @Summary Индикатор черновика датировки
// @Tags Датировки событий
// @Produce json
// @Success 200 {object} EventDatingCart
// @Router /event_datings/cart [get]
func (h *Handler) GetEventDatingCart(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, EventDatingCart{})
}
