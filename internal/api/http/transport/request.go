package transport

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/leoninew/pomelo-orbit/internal/api/http/requestid"
	"google.golang.org/protobuf/proto"
)

const MaxJSONRequestBodyBytes int64 = 4 << 20

func DecodeJSON(c *gin.Context, message proto.Message) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxJSONRequestBodyBytes)
	data, err := io.ReadAll(c.Request.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			_ = c.Error(err)
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, ErrorResp{
				Code:      "payload_too_large",
				Error:     "Request body is too large",
				RequestId: requestid.FromGinContext(c),
			})
		}
		return err
	}
	return UnmarshalProtoJSON(data, message)
}

func QueryInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

// ProjectId returns the trimmed project_id query parameter.
func ProjectId(c *gin.Context) string {
	return strings.TrimSpace(c.Query("project_id"))
}
