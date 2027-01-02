package handlers

import (
	"errors"
	"net/netip"
	"strconv"

	"github.com/gin-gonic/gin"
	"video-server/internal/response"
	"video-server/internal/services"
)

// 栖居没有视频账号。只接受回环地址或直接连接的内网终端，不通过反向代理公开接口。
func weatherLAN(c *gin.Context) {
	peer, err := netip.ParseAddrPort(c.Request.RemoteAddr)
	ip := peer.Addr().Unmap()
	if err != nil || !(ip.IsPrivate() || ip.IsLoopback()) || c.GetHeader("Forwarded") != "" || c.GetHeader("X-Forwarded-For") != "" || c.GetHeader("X-Real-IP") != "" {
		c.AbortWithStatusJSON(403, gin.H{"code": 403, "msg": "仅限家庭局域网"})
		return
	}
	c.Next()
}

func registerHomeWeather(v1 *gin.RouterGroup, w *services.HomeWeather) {
	group := v1.Group("/weather", weatherLAN)
	group.GET("/cities", func(c *gin.Context) {
		data, err := w.Cities(c.Request.Context(), c.Query("q"))
		sendWeather(c, data, err)
	})
	group.GET("/forecast", func(c *gin.Context) {
		lat, e1 := strconv.ParseFloat(c.Query("lat"), 64)
		lon, e2 := strconv.ParseFloat(c.Query("lon"), 64)
		if e1 != nil || e2 != nil {
			response.Error(c, 400, "请提供有效的城市坐标")
			return
		}
		data, err := w.Forecast(c.Request.Context(), lat, lon)
		sendWeather(c, data, err)
	})
}

func sendWeather(c *gin.Context, data services.WeatherResult, err error) {
	switch {
	case err == nil:
		response.JSON(c, 0, "", data)
	case errors.Is(err, services.ErrWeatherInput):
		response.Error(c, 400, "请检查城市名或坐标")
	case errors.Is(err, services.ErrWeatherBusy):
		response.Error(c, 429, "查询频繁，请稍后再试")
	default:
		response.Error(c, 503, "天气数据暂不可用")
	}
}
