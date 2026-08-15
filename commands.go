package main

// The command table is the single source of truth: dispatch, `help`, and
// `schema` all read from it. Each Cmd maps one Grain API endpoint.

type Arg struct {
	Name     string // fills {Name} in Path
	Required bool
	Help     string
}

type Flag struct {
	Name string // e.g. "title"
	Dest string // "body" (JSON field) or "query" (URL query param)
	Type string // "string" | "bool" | "int"
	Help string
}

type Cmd struct {
	Name    string // "recordings list" — first two tokens dispatch to it
	Summary string
	Method  string // GET/POST/PATCH/PUT/DELETE
	Path    string // template using {arg} placeholders, relative to Prefix
	Prefix  string // "" -> default v2 prefix; else literal (e.g. oauth)
	Args    []Arg  // positional args in order
	Flags   []Flag
	Body    bool   // accepts --json request body
	List    string // response key holding the array (enables --page-all); "" = not a list
	Kind    string // "" json (default) | "text" | "binary"
}

// commands lists every endpoint. Keep alphabetical-ish by resource.
var commands = []Cmd{
	// --- Recordings ---
	{
		Name: "recordings list", Summary: "List recordings (cursor-paginated).",
		Method: "POST", Path: "/recordings", Body: true, List: "recordings",
		Flags: []Flag{{"cursor", "body", "string", "Pagination cursor."}},
	},
	{
		Name: "recordings get", Summary: "Retrieve a single recording.",
		Method: "POST", Path: "/recordings/{id}", Body: true,
		Args: []Arg{{"id", true, "Recording ID."}},
	},
	{
		Name: "recordings transcript", Summary: "Get a recording transcript (json|txt|vtt|srt).",
		Method: "GET", Path: "/recordings/{id}/transcript", Kind: "text",
		Args:  []Arg{{"id", true, "Recording ID."}},
		Flags: []Flag{{"format", "special", "string", "json (default) | txt | vtt | srt."}},
	},
	{
		Name: "recordings download", Summary: "Download the recording media (bytes to stdout or --out).",
		Method: "GET", Path: "/recordings/{id}/download", Kind: "binary",
		Args: []Arg{{"id", true, "Recording ID."}},
	},
	{
		Name: "recordings upload", Summary: "Generate an upload URL.",
		Method: "POST", Path: "/recordings/upload", Body: true,
	},
	{
		Name: "recordings update", Summary: "Update a recording (e.g. title).",
		Method: "PATCH", Path: "/recordings/{id}", Body: true,
		Args:  []Arg{{"id", true, "Recording ID."}},
		Flags: []Flag{{"title", "body", "string", "New title."}},
	},
	// --- Tags ---
	{
		Name: "recordings tag-add", Summary: "Add a tag to a recording.",
		Method: "PUT", Path: "/recordings/{id}/tags", Body: true,
		Args:  []Arg{{"id", true, "Recording ID."}},
		Flags: []Flag{{"tag", "body", "string", "Tag text."}},
	},
	{
		Name: "recordings tag-remove", Summary: "Remove a tag from a recording.",
		Method: "DELETE", Path: "/recordings/{id}/tags/{tag}",
		Args: []Arg{{"id", true, "Recording ID."}, {"tag", true, "Tag text."}},
	},
	// --- Sharing ---
	{
		Name: "recordings share-user", Summary: "Share a recording with a user.",
		Method: "PUT", Path: "/recordings/{id}/users", Body: true,
		Args:  []Arg{{"id", true, "Recording ID."}},
		Flags: []Flag{{"user_id", "body", "string", "User to share with."}},
	},
	{
		Name: "recordings unshare-user", Summary: "Unshare a recording from a user.",
		Method: "DELETE", Path: "/recordings/{id}/users/{user_id}",
		Args: []Arg{{"id", true, "Recording ID."}, {"user_id", true, "User ID."}},
	},
	{
		Name: "recordings share-team", Summary: "Share a recording with a team.",
		Method: "PUT", Path: "/recordings/{id}/teams/{team_id}",
		Args: []Arg{{"id", true, "Recording ID."}, {"team_id", true, "Team ID."}},
	},
	{
		Name: "recordings unshare-team", Summary: "Unshare a recording from a team.",
		Method: "DELETE", Path: "/recordings/{id}/teams/{team_id}",
		Args: []Arg{{"id", true, "Recording ID."}, {"team_id", true, "Team ID."}},
	},
	// --- Webhooks ---
	{
		Name: "hooks list", Summary: "List webhooks.",
		Method: "POST", Path: "/hooks", Body: true, List: "hooks",
	},
	{
		Name: "hooks create", Summary: "Create a webhook.",
		Method: "POST", Path: "/hooks/create", Body: true,
		Flags: []Flag{
			{"url", "body", "string", "Delivery URL."},
			{"action", "body", "string", "Event type, e.g. recording_added."},
		},
	},
	{
		Name: "hooks delete", Summary: "Delete a webhook.",
		Method: "DELETE", Path: "/hooks/{hook_id}",
		Args: []Arg{{"hook_id", true, "Webhook ID."}},
	},
	// --- Workspace ---
	{Name: "users list", Summary: "List workspace users.", Method: "POST", Path: "/users", Body: true, List: "users"},
	{Name: "teams list", Summary: "List teams.", Method: "POST", Path: "/teams", Body: true, List: "teams"},
	{Name: "meeting-types list", Summary: "List meeting types.", Method: "POST", Path: "/meeting_types", Body: true, List: "meeting_types"},
	// --- OAuth ---
	{
		Name: "oauth token", Summary: "Generate or refresh an OAuth2 access token.",
		Method: "POST", Path: "/oauth2/token", Prefix: "/_/public-api", Body: true,
		Flags: []Flag{
			{"grant_type", "body", "string", "authorization_code | refresh_token."},
			{"client_id", "body", "string", "OAuth client ID."},
			{"client_secret", "body", "string", "OAuth client secret."},
			{"code", "body", "string", "Authorization code."},
			{"refresh_token", "body", "string", "Refresh token."},
			{"redirect_uri", "body", "string", "Redirect URI."},
		},
	},
}

func findCmd(tokens []string) (*Cmd, []string) {
	// Match the longest command name (1 or 2 tokens) against leading args.
	for n := 2; n >= 1; n-- {
		if len(tokens) < n {
			continue
		}
		name := join(tokens[:n])
		for i := range commands {
			if commands[i].Name == name {
				return &commands[i], tokens[n:]
			}
		}
	}
	return nil, tokens
}

func join(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " "
		}
		out += p
	}
	return out
}
