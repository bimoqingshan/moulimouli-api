package controller

import (
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

func ClientV1ListTransferTargets(c *gin.Context) {
	clientV1OK(c, service.ListEnabledClientV1TransferTargets())
}

func ClientV1ListMyTransfers(c *gin.Context) {
	userID := c.GetInt("id")
	if userID <= 0 {
		clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "unauthorized")
		return
	}
	items, err := model.ListClientV1QuotaTransfersByUser(userID, 20)
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to load transfers")
		return
	}
	clientV1OK(c, items)
}

type clientV1CreateTransferRequest struct {
	TargetProduct string  `json:"target_product"`
	Amount        float64 `json:"amount"`
	USDAmount     float64 `json:"usd_amount"`
}

func ClientV1CreateQuotaTransfer(c *gin.Context) {
	userID := c.GetInt("id")
	if userID <= 0 {
		clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "unauthorized")
		return
	}
	var req clientV1CreateTransferRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	transferAmount := req.Amount
	if transferAmount <= 0 {
		transferAmount = req.USDAmount
	}
	entry, err := service.ExecuteClientV1QuotaTransfer(
		c.Request.Context(),
		userID,
		strings.TrimSpace(req.TargetProduct),
		transferAmount,
		resolveClientV1OIDCIssuer(c),
	)
	if err != nil {
		if errors.Is(err, model.ErrClientV1InsufficientQuota) {
			clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "insufficient quota balance")
			return
		}
		if entry != nil && entry.Status == model.ClientV1TransferStatusPending {
			c.JSON(http.StatusAccepted, gin.H{
				"code":    0,
				"message": err.Error(),
				"data":    entry,
			})
			return
		}
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, err.Error())
		return
	}
	clientV1OK(c, entry)
}

func ClientV1RetryQuotaTransfer(c *gin.Context) {
	userID := c.GetInt("id")
	if userID <= 0 {
		clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "unauthorized")
		return
	}
	transferID := strings.TrimSpace(c.Param("id"))
	entry, err := model.GetClientV1QuotaTransferByIDForUser(transferID, userID)
	if err != nil {
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "transfer not found")
		return
	}
	if entry.Status != model.ClientV1TransferStatusPending {
		clientV1OK(c, entry)
		return
	}
	target, err := service.FindEnabledClientV1TransferTarget(entry.TargetProduct)
	if err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, err.Error())
		return
	}
	updated, err := service.DispatchClientV1QuotaTransfer(c.Request.Context(), entry, target, resolveClientV1OIDCIssuer(c))
	if err != nil {
		if updated != nil && updated.Status == model.ClientV1TransferStatusPending {
			c.JSON(http.StatusAccepted, gin.H{
				"code":    0,
				"message": err.Error(),
				"data":    updated,
			})
			return
		}
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, err.Error())
		return
	}
	clientV1OK(c, updated)
}

func ClientV1AdminGetTransferConfig(c *gin.Context) {
	clientV1OK(c, service.RedactClientV1TransferConfig(service.GetClientV1TransferConfig()))
}

func ClientV1AdminSaveTransferConfig(c *gin.Context) {
	var input service.ClientV1TransferConfig
	if err := common.DecodeJson(c.Request.Body, &input); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	saved, err := service.SaveClientV1TransferConfig(input)
	if err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, err.Error())
		return
	}
	clientV1OK(c, saved)
}
