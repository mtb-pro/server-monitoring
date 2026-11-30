package httppr

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

type Response struct {
	Error interface{} `json:"error"`
	Data  interface{} `json:"data"`
}

func SetResponse(data interface{}, err error) *Response {
	resp := &Response{}
	if err != nil {
		resp.Error = err.Error()
		return resp
	}
	resp.Data = data
	return resp
}

func ResponseError(c echo.Context, statusCode int, err error) error {
	return c.JSON(statusCode, SetResponse(nil, err))
}

func ResponseValidationError(c echo.Context, err error) error {
	return c.JSON(http.StatusBadRequest, Response{Error: err.Error()})
}

func ResponseUnauthorizedError(c echo.Context, err error) error {
	return c.JSON(http.StatusUnauthorized, Response{Error: err.Error()})
}