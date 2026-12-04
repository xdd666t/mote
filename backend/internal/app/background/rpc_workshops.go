package background

func (g *RuntimeGraph) registerWorkshopRPC() {
	g.registerAIHubRPC()
	g.registerVisionRPC()
	g.registerDocRPC()
	g.registerMediaRPC()
	g.registerSysGeekRPC()
}
