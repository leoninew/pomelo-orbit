package routes

import (
	"github.com/gin-gonic/gin"
	dnshandler "github.com/leoninew/pomelo-orbit/internal/api/http/handler/dns"
)

func (r Router) registerDNS(engine *gin.Engine) {
	handler := dnshandler.New(r.deps.DNSService, r.deps.Authenticator)
	engine.GET("/api/dns/config", handler.GetConfig)
	engine.PUT("/api/dns/config", handler.UpdateConfig)
	engine.DELETE("/api/dns/config", handler.ClearConfig)
	engine.GET("/api/dns/zone", handler.ListZones)
	engine.GET("/api/dns/domain", handler.ListManagedDomains)
	engine.PUT("/api/dns/domain/:zone_id", handler.UpdateManagedDomain)
	engine.GET("/api/dns/zone/:zone_id/record", handler.ListRecords)
	engine.POST("/api/dns/zone/:zone_id/record", handler.CreateRecord)
	engine.DELETE("/api/dns/zone/:zone_id/record/:record_id", handler.DeleteRecord)
	engine.PUT("/api/dns/zone/:zone_id/record/:record_id", handler.UpdateRecord)
}
