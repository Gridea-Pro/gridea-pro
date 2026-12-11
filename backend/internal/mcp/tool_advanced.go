package mcp

import (
	"context"
	"fmt"
	"gridea-pro/backend/internal/deploy"
	"gridea-pro/backend/internal/engine"
	"gridea-pro/backend/internal/service"
	"strings"
	"sync"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Render Site
func renderSiteTool() mcp.Tool {
	return mcp.NewTool("render_site", mcp.WithDescription("Render the static site. Call this after making changes to posts or settings."))
}

func renderSiteHandler(s *engine.Engine, warnings *warningCollector) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		warnings.reset()
		if err := s.RenderAll(ctx); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Render failed: %v", err)), nil
		}
		return mcp.NewToolResultText("Site rendered successfully" + formatWarnings(warnings.take())), nil
	}
}

// formatWarnings 把渲染警告附在结果后面。桌面端会弹提示，MCP 没有界面，不返回的话 AI 和用户都不知道。
func formatWarnings(msgs []string) string {
	if len(msgs) == 0 {
		return ""
	}
	return "\n\nWarnings:\n- " + strings.Join(msgs, "\n- ")
}

// Deploy Site
func deploySiteTool() mcp.Tool {
	return mcp.NewTool("deploy_site",
		mcp.WithDescription("Render the site and deploy it to every deploy platform enabled in Gridea Pro (GitHub Pages, Cloudflare, EdgeOne, ESA, Vercel, Netlify, SFTP, etc.), in parallel, exactly like the Deploy button in the app. Platform credentials saved in the app are used automatically. Platforms whose live version already matches are skipped. Requires DEPLOY_ENABLED=true."),
		mcp.WithBoolean("confirm", mcp.Description("Set to true to confirm deployment"), mcp.Required()),
	)
}

func deploySiteHandler(settingService *service.SettingService, deployService *service.DeployService, warnings *warningCollector) server.ToolHandlerFunc {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if !request.GetBool("confirm", false) {
			setting, err := settingService.GetSetting(ctx)
			if err != nil {
				return mcp.NewToolResultError(fmt.Sprintf("Failed to load settings: %v", err)), nil
			}
			platforms := setting.EnabledPlatforms
			if len(platforms) == 0 {
				platforms = []string{setting.Platform}
			}
			var lines []string
			for _, p := range platforms {
				ps := setting.Clone()
				ps.Platform = p
				lines = append(lines, fmt.Sprintf("  - %s (domain: %s)", deploy.PlatformDisplayName(p), ps.Domain()))
			}
			return mcp.NewToolResultText(fmt.Sprintf(
				"⚠️ CONFIRMATION REQUIRED\nDeploy the site to these platforms?\n%s\nCall deploy_site again with confirm=true to proceed.",
				strings.Join(lines, "\n"),
			)), nil
		}

		var mu sync.Mutex
		var log []string
		logf := func(msg string) {
			mu.Lock()
			log = append(log, msg)
			mu.Unlock()
		}

		warnings.reset()
		err := deployService.Deploy(ctx, logf)
		mu.Lock()
		out := strings.Join(log, "\n") + formatWarnings(warnings.take())
		mu.Unlock()
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Deployment failed: %v\n\nLog:\n%s", err, out)), nil
		}
		return mcp.NewToolResultText("Site deployed successfully.\n\nLog:\n" + out), nil
	}
}
