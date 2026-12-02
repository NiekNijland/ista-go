package ista

type (
	Engine         = engine
	EngineRequest  = engineRequest
	EngineResponse = engineResponse
	EngineSettings = engineSettings
	Authenticator  = authenticator
	Session        = session
)

var (
	NavigateRequest   = navigateRequest
	SubmitFormRequest = submitFormRequest
	APIRequest        = apiRequest
	APIGetRequest     = apiGetRequest
	PageRequest       = pageRequest
)

const (
	APIAuthorization = apiAuthorization
	CSRFHeader       = csrfHeader
)

func NewEngine(transport Transport, clock Clock, settings EngineSettings) *Engine {
	return newEngine(transport, clock, systemRand{}, settings)
}

func NewAuthenticator(eng *Engine, cache Cache, username, password string) *Authenticator {
	return newAuthenticator(eng, cacheStore{cache: cache, ttl: defaultCacheTTL}, username, password)
}

func NewSession(csrfToken, userKey string) Session {
	return session{csrfToken: csrfToken, userKey: userKey}
}

func (r EngineRequest) Kind() string { return r.kind.String() }

func (r EngineRequest) HasBody() bool { return r.form != nil || r.hasPayload }

func (r EngineResponse) Status() int { return r.status }

func (r EngineResponse) Body() string { return r.body }

func (r EngineResponse) URL() string { return r.url }

func (s Session) CSRFToken() string { return s.csrfToken }

func (s Session) UserKey() string { return s.userKey }

func (s Session) CreatedAt() int64 { return s.createdAt.Unix() }

var EncodeForm = encodeForm

func ResolveURL(base, ref string) string { return resolveURL(base, ref) }
