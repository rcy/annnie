package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"goirc/db/model"
	"goirc/handlers/lua"
	"goirc/internal/tmdb"
	"goirc/internal/worldcup"
	db "goirc/model"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

type reasoningMessage struct {
	Reasoning        string `json:"reasoning"`
	ReasoningContent string `json:"reasoning_content"`
}

type OpenRouterCredits struct {
	TotalCredits float64 `json:"total_credits"`
	TotalUsage   float64 `json:"total_usage"`
}

type openRouterCreditsResponse struct {
	Data OpenRouterCredits `json:"data"`
}

func GetOpenRouterCredits(ctx context.Context) (*OpenRouterCredits, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://openrouter.ai/api/v1/credits", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("OPENROUTER_API_KEY"))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("%s: %s", resp.Status, body)
	}

	var credits openRouterCreditsResponse
	if err := json.NewDecoder(resp.Body).Decode(&credits); err != nil {
		return nil, err
	}
	return &credits.Data, nil
}

var defaultTools = []openai.ChatCompletionToolUnionParam{
	openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
		Name:        "get_current_time",
		Description: openai.String("Returns the current date and time."),
		Parameters: openai.FunctionParameters{
			"type":       "object",
			"properties": map[string]any{},
			"required":   []string{},
		},
	}),
	openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
		Name:        "get_sports_scores",
		Description: openai.String("Returns scores for a sports league on a given date (YYYYMMDD). Supported leagues: nfl, nba, mlb, nhl, mls."),
		Parameters: openai.FunctionParameters{
			"type": "object",
			"properties": map[string]any{
				"league": map[string]any{
					"type":        "string",
					"description": "The sports league, e.g. nfl, nba, mlb, nhl, mls",
					"enum":        []string{"nfl", "nba", "mlb", "nhl", "mls"},
				},
				"date": map[string]any{
					"type":        "string",
					"description": "The date in YYYYMMDD format, e.g. 20260609",
				},
			},
			"required": []string{"league", "date"},
		},
	}),
	openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
		Name:        "get_nick_timezone",
		Description: openai.String("Looks up a user's timezone by IRC nick from the database."),
		Parameters: openai.FunctionParameters{
			"type": "object",
			"properties": map[string]any{
				"nick": map[string]any{
					"type":        "string",
					"description": "The IRC nick to look up",
				},
			},
			"required": []string{"nick"},
		},
	}),
	openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
		Name:        "get_worldcup_next_match",
		Description: openai.String("Returns the next World Cup match for a given country."),
		Parameters: openai.FunctionParameters{
			"type": "object",
			"properties": map[string]any{
				"country": map[string]any{
					"type":        "string",
					"description": "The country name, TLA code, or substring, e.g. Brazil, BRA, USA",
				},
			},
			"required": []string{"country"},
		},
	}),
	// openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
	// 	Name:        "execute_lua",
	// 	Description: openai.String("Execute Lua code in a persistent sandbox and return the output. Available: print(...), http.get(url), http.json(url)."),
	// 	Parameters: openai.FunctionParameters{
	// 		"type": "object",
	// 		"properties": map[string]any{
	// 			"code": map[string]any{
	// 				"type":        "string",
	// 				"description": "The Lua code to execute.",
	// 			},
	// 		},
	// 		"required": []string{"code"},
	// 	},
	// }),
	openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
		Name:        "get_movie_info",
		Description: openai.String("Searches for a movie by title and optional year, returns the top result with rating, release year, and overview."),
		Parameters: openai.FunctionParameters{
			"type": "object",
			"properties": map[string]any{
				"title": map[string]any{
					"type":        "string",
					"description": "The movie title to search for",
				},
				"year": map[string]any{
					"type":        "string",
					"description": "Optional release year, e.g. 1999",
				},
			},
			"required": []string{"title"},
		},
	}),
}

var espnLeagues = map[string]string{
	"nfl": "football/nfl",
	"nba": "basketball/nba",
	"mlb": "baseball/mlb",
	"nhl": "hockey/nhl",
	"mls": "soccer/usa.1",
}

func getSportsScores(ctx context.Context, league string, date string) (string, error) {
	path, ok := espnLeagues[league]
	if !ok {
		return "", fmt.Errorf("unknown league: %s", league)
	}

	url := "https://site.api.espn.com/apis/site/v2/sports/" + path + "/scoreboard"
	if date == "" {
		return "", fmt.Errorf("date missing")
	}
	url += "?dates=" + date

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("%s: %s", resp.Status, body)
	}

	var result struct {
		Events []struct {
			Name      string `json:"name"`
			ShortName string `json:"shortName"`
			Status    struct {
				Type struct {
					Description string `json:"description"`
					ShortDetail string `json:"shortDetail"`
					Completed   bool   `json:"completed"`
				} `json:"type"`
				DisplayClock string `json:"displayClock"`
				Period       int    `json:"period"`
			} `json:"status"`
			Competitions []struct {
				Competitors []struct {
					HomeAway string `json:"homeAway"`
					Score    string `json:"score"`
					Team     struct {
						Abbreviation string `json:"abbreviation"`
					} `json:"team"`
				} `json:"competitors"`
			} `json:"competitions"`
		} `json:"events"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}

	if len(result.Events) == 0 {
		return "No games found.", nil
	}

	var lines []string
	for _, event := range result.Events {
		status := event.Status.Type.Description
		if event.Status.Type.Completed {
			status = "Final"
		} else if event.Status.Period > 0 && event.Status.DisplayClock != "" {
			status = fmt.Sprintf("Q%d %s", event.Status.Period, event.Status.DisplayClock)
		} else if event.Status.Type.ShortDetail != "" {
			status = event.Status.Type.ShortDetail
		}

		score := event.ShortName
		if len(event.Competitions) > 0 {
			comp := event.Competitions[0]
			var away, home string
			for _, c := range comp.Competitors {
				if c.HomeAway == "away" {
					away = fmt.Sprintf("%s %s", c.Team.Abbreviation, c.Score)
				} else {
					home = fmt.Sprintf("%s %s", c.Team.Abbreviation, c.Score)
				}
			}
			if away != "" && home != "" {
				score = fmt.Sprintf("%s @ %s", away, home)
			}
		}

		lines = append(lines, fmt.Sprintf("%s (%s)", score, status))
	}

	return strings.Join(lines, "\n"), nil
}

func handleTool(ctx context.Context, name string, args string) (string, error) {
	switch name {
	case "get_current_time":
		return time.Now().Format(time.RFC1123), nil
	case "get_sports_scores":
		var params struct {
			League string `json:"league"`
			Date   string `json:"date"`
		}
		if err := json.Unmarshal([]byte(args), &params); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		return getSportsScores(ctx, params.League, params.Date)
	case "get_nick_timezone":
		var params struct {
			Nick string `json:"nick"`
		}
		if err := json.Unmarshal([]byte(args), &params); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		q := model.New(db.DB)
		tz, err := q.GetNickTimezone(ctx, params.Nick)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Sprintf("no timezone set for %s", params.Nick), nil
			}
			return "", fmt.Errorf("GetNickTimezone: %w", err)
		}
		return tz.Tz, nil
	case "get_worldcup_next_match":
		var params struct {
			Country string `json:"country"`
		}
		if err := json.Unmarshal([]byte(args), &params); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		return worldcup.NextMatch(params.Country)
	case "execute_lua":
		var params struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal([]byte(args), &params); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		result, err := lua.Eval(params.Code)
		if err != nil {
			return "", fmt.Errorf("lua.Eval: %w", err)
		}
		return result, nil
	case "save_lua_script":
		var params struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal([]byte(args), &params); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		if err := lua.SaveScript(params.Code); err != nil {
			return "", err
		}
		return "lua script saved and loaded", nil
	case "view_lua_script":
		code, err := lua.GetScript()
		if err != nil {
			return "", fmt.Errorf("get lua script: %w", err)
		}
		if code == "" {
			return "(no lua script persisted yet)", nil
		}
		return code, nil
	case "get_movie_info":
		var params struct {
			Title string `json:"title"`
			Year  string `json:"year"`
		}
		if err := json.Unmarshal([]byte(args), &params); err != nil {
			return "", fmt.Errorf("invalid args: %w", err)
		}
		results, err := tmdb.Search(params.Title, params.Year)
		if err != nil {
			return "", fmt.Errorf("tmdb.Search: %w", err)
		}
		if len(results) == 0 {
			return fmt.Sprintf("no results found for %q", params.Title), nil
		}
		m := results[0]

		out := fmt.Sprintf("%s (%s) | Rating: %.1f/10 | %s",
			m.Title, m.ReleaseDate, m.VoteAverage, m.Overview)

		cast, crew, err := tmdb.Credits(m.ID)
		if err == nil {
			topCast := cast
			if len(topCast) > 5 {
				topCast = topCast[:5]
			}
			if len(topCast) > 0 {
				var parts []string
				for _, c := range topCast {
					parts = append(parts, fmt.Sprintf("%s as %s", c.Name, c.Character))
				}
				out += "\nCast: " + strings.Join(parts, ", ")
			}

			keyJobs := []string{"Director", "Screenplay", "Producer", "Writer", "Story"}
			var shown []string
			for _, kj := range keyJobs {
				for _, cm := range crew {
					if cm.Job == kj {
						shown = append(shown, fmt.Sprintf("%s (%s)", cm.Name, cm.Job))
						if len(shown) >= 3 {
							break
						}
					}
				}
				if len(shown) >= 3 {
					break
				}
			}
			if len(shown) > 0 {
				out += "\n" + strings.Join(shown, ", ")
			}
		}

		if len(out) > 1500 {
			out = out[:1500] + "…"
		}
		return out, nil
	default:
		if c := resolveMCPClient(ctx); c != nil {
			realName := MCPToolRealName(name)
			if tool := c.FindTool(realName); tool != nil {
				var argsMap map[string]any
				if err := json.Unmarshal([]byte(args), &argsMap); err == nil {
					return c.CallTool(ctx, realName, argsMap)
				}
				return c.CallTool(ctx, realName, nil)
			}
		}
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

type Params struct {
	SystemPrompt string
	UserPrompt   string
	UseTools     bool
	Tools        []openai.ChatCompletionToolUnionParam
}

func CompleteOpenRouter(ctx context.Context, params Params) (string, error) {
	diagFn := diagFuncFromContext(ctx)
	if diagFn == nil {
		return "", fmt.Errorf("diagFuncFromContext did not return a function")
	}

	diagFn("--- " + params.UserPrompt)

	client := openai.NewClient(
		option.WithBaseURL("https://openrouter.ai/api/v1"),
		option.WithAPIKey(os.Getenv("OPENROUTER_API_KEY")),
	)

	messages := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(params.SystemPrompt),
		openai.UserMessage(params.UserPrompt),
	}

	tools := params.Tools
	if params.UseTools && tools == nil {
		tools = defaultTools
		if c := resolveMCPClient(ctx); c != nil {
			for _, t := range c.ListTools() {
				props := t.Input
				if props == nil {
					props = map[string]any{}
				}
				required := t.Required
				if required == nil {
					required = []string{}
				}
				tools = append(tools, openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
					Name:        MCPToolName(t.Name),
					Description: openai.String(t.Help),
					Parameters: openai.FunctionParameters{
						"type":       "object",
						"properties": props,
						"required":   required,
					},
				}))
			}
		}
	}

	for {
		resp, err := client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
			Model:     getModel(ctx),
			Messages:  messages,
			Tools:     tools,
			MaxTokens: openai.Int(maxOutputTokens),
		})
		if err != nil {
			diagFn("ERR " + err.Error())
			if isBillingError(err) {
				return "", ErrBilling
			}
			return "", fmt.Errorf("chat completion failed: %w", err)
		}

		var costResp struct {
			Usage struct {
				Cost *float64 `json:"cost"`
			} `json:"usage"`
		}
		if err := json.Unmarshal([]byte(resp.RawJSON()), &costResp); err == nil && costResp.Usage.Cost != nil {
			diagFn(fmt.Sprintf("COST $%.6f", *costResp.Usage.Cost))
		}

		if len(resp.Choices) == 0 {
			return "", fmt.Errorf("no completion choices returned")
		}

		choice := resp.Choices[0]
		msg := choice.Message

		var rsnMsg reasoningMessage
		if err := json.Unmarshal([]byte(msg.RawJSON()), &rsnMsg); err == nil {
			reasoning := rsnMsg.ReasoningContent
			if reasoning == "" {
				reasoning = rsnMsg.Reasoning
			}
			if reasoning != "" {
				diagFn("RSN " + reasoning)
			}
		}

		if choice.FinishReason == "tool_calls" {
			messages = append(messages, msg.ToParam())
			for _, call := range msg.ToolCalls {
				result, err := handleTool(ctx, call.Function.Name, call.Function.Arguments)
				if err != nil {
					diagFn("ERR " + err.Error())
					return "", err
				}
				diagFn(fmt.Sprintf("TOOL %s(%v) -> %s", call.Function.Name, call.Function.Arguments, result))

				messages = append(messages, openai.ToolMessage(result, call.ID))
			}
			continue
		}

		diagFn("OUT " + msg.Content)

		return msg.Content, nil
	}
}
