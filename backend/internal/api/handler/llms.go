package handler

import "net/http"

// llmsTxt is the llms.txt agent index (feature: growth).
const llmsTxt = `# LeadEcho

> LeadEcho finds buying-intent social mentions (Reddit, Hacker News, X, LinkedIn, Bluesky, Dev.to and more), drafts replies grounded in your own knowledge base, tracks UTM clicks through to revenue, and syncs qualified leads to HubSpot or Attio. It closes the loop: reply -> posted -> clicked -> revenue. Open source (AGPL-3.0), hosted at https://leadecho.app or self-hosted.

## For agents

- MCP endpoint: https://leadecho.app/api/mcp (Streamable HTTP; authenticate with a workspace API key as a Bearer token)
- REST API base: https://leadecho.app/api/public/v1 (send the workspace API key as an Authorization: Bearer header)
- Key check: GET https://leadecho.app/api/public/v1/probe returns 200 for a valid key and 401 for an invalid one
- Workspace API keys: create and revoke them in the dashboard under Settings -> API & MCP
- MCP tools: search_mentions, list_leads, get_lead, create_listener, tune_listener, mute, draft_reply, queue_reply, push_to_crm, set_stage, attribution_report, weekly_summary

## Docs

- [README](https://github.com/rohansx/leadecho#readme): what it does, self-hosting, configuration
- [Agent skills](https://github.com/rohansx/leadecho/tree/master/docs/skills): copy-paste prompts for Claude/ChatGPT via MCP (setup, triage, lead sweep, attribution review)
- [Architecture notes](https://github.com/rohansx/leadecho/tree/master/docs): design docs for the backend, scoring and event pipeline
- [Source code](https://github.com/rohansx/leadecho)
`

// LLMSTxt serves GET /llms.txt.
func LLMSTxt(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(llmsTxt))
}
