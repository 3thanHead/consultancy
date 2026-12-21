package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// OSM searches OpenStreetMap for businesses of a kind in a place, such as
// "accountants in Bristol". It's free and needs no key (#529): Nominatim
// finds the place, and Overpass lists the businesses there with a website.
// Only a minority of businesses list a website on OpenStreetMap, so results
// are fewer than a web search's, but every one is a real, mapped business.
//
// The kind of business must be one of osmKinds, which map plain names to
// OpenStreetMap tags. Both services are run by volunteers: OSM keeps to
// Nominatim's limit of one request a second, caches each place's area, and
// tries the next Overpass server when one is busy.
type OSM struct {
	cfg    OSMConfig
	client *http.Client

	mu        sync.Mutex // guards lastPlace and areas
	lastPlace time.Time  // when Nominatim was last called
	areas     map[string]osmArea
}

// OSMConfig configures OSM. Zero values take the defaults.
type OSMConfig struct {
	NominatimURL string        // default https://nominatim.openstreetmap.org
	OverpassURLs []string      // tried in order; default DefaultOverpassURLs
	UserAgent    string        // required by both services' usage policies
	Timeout      time.Duration // per request; default 45s
	MaxResults   int           // businesses per search; default 20
	MinInterval  time.Duration // between Nominatim requests; default 1s
	RetryWait    time.Duration // wait before trying the Overpass servers again; default 2s
	MaxWait      time.Duration // for one whole search, retries included; default 90s
}

// Defaults for OSMConfig.
const (
	DefaultNominatimURL = "https://nominatim.openstreetmap.org"
)

// DefaultOverpassURLs are public Overpass instances listed on the OpenStreetMap
// wiki, tried in order: the main one, then a mirror for when it's overloaded.
var DefaultOverpassURLs = []string{
	"https://overpass-api.de/api/interpreter",
	"https://maps.mail.ru/osm/tools/overpass/api/interpreter",
}

// NewOSM returns a Searcher that searches OpenStreetMap.
func NewOSM(cfg OSMConfig) *OSM {
	if cfg.NominatimURL == "" {
		cfg.NominatimURL = DefaultNominatimURL
	}
	// A list from an env var may have spaces or empty entries ("a, b,").
	var servers []string
	for _, u := range cfg.OverpassURLs {
		if u = strings.TrimSpace(u); u != "" {
			servers = append(servers, u)
		}
	}
	if len(servers) == 0 {
		servers = DefaultOverpassURLs
	}
	cfg.OverpassURLs = servers
	if cfg.UserAgent == "" {
		cfg.UserAgent = "ConsultancyBot/0.1"
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 45 * time.Second
	}
	if cfg.MaxResults <= 0 {
		cfg.MaxResults = 20
	}
	if cfg.MinInterval <= 0 {
		cfg.MinInterval = time.Second
	}
	if cfg.RetryWait <= 0 {
		cfg.RetryWait = 2 * time.Second
	}
	if cfg.MaxWait <= 0 {
		cfg.MaxWait = 90 * time.Second
	}
	return &OSM{cfg: cfg, client: &http.Client{Timeout: cfg.Timeout}, areas: map[string]osmArea{}}
}

// osmKind is a kind of business the search knows: its names, and the
// OpenStreetMap tags (key, value) that mark it; any of them matches.
type osmKind struct {
	names []string
	tags  [][2]string
}

// osmKinds are the kinds of business OSM can search for, chosen from the
// businesses docs/services.md serves. Names are singular; plurals match too.
var osmKinds = []osmKind{
	{[]string{"accountant", "accounting firm", "bookkeeper"}, [][2]string{{"office", "accountant"}}},
	{[]string{"lawyer", "law firm", "solicitor", "attorney"}, [][2]string{{"office", "lawyer"}}},
	{[]string{"estate agent", "real estate agent", "realtor"}, [][2]string{{"office", "estate_agent"}}},
	{[]string{"insurance agent", "insurance broker", "insurance company"}, [][2]string{{"office", "insurance"}}},
	{[]string{"financial advisor", "financial adviser"}, [][2]string{{"office", "financial_advisor"}}},
	{[]string{"logistics company", "freight company", "haulier"}, [][2]string{{"office", "logistics"}}},
	{[]string{"courier"}, [][2]string{{"office", "courier"}}},
	{[]string{"architect", "architecture firm"}, [][2]string{{"office", "architect"}}},
	{[]string{"engineering firm", "engineer"}, [][2]string{{"office", "engineer"}}},
	{[]string{"it company", "it services company", "managed service provider"}, [][2]string{{"office", "it"}}},
	{[]string{"marketing agency", "advertising agency"}, [][2]string{{"office", "advertising_agency"}}},
	{[]string{"recruitment agency", "employment agency", "staffing agency"}, [][2]string{{"office", "employment_agency"}}},
	{[]string{"property management company", "property manager", "letting agent"}, [][2]string{{"office", "property_management"}}},
	{[]string{"consulting firm", "consultant"}, [][2]string{{"office", "consulting"}}},
	{[]string{"construction company", "builder", "building contractor"}, [][2]string{{"craft", "builder"}, {"office", "construction_company"}}},
	{[]string{"plumber", "plumbing company"}, [][2]string{{"craft", "plumber"}}},
	{[]string{"electrician", "electrical contractor"}, [][2]string{{"craft", "electrician"}}},
	{[]string{"hvac company", "heating engineer"}, [][2]string{{"craft", "hvac"}}},
	{[]string{"roofer", "roofing company"}, [][2]string{{"craft", "roofer"}}},
	{[]string{"carpenter", "joiner"}, [][2]string{{"craft", "carpenter"}}},
	{[]string{"painter", "decorator"}, [][2]string{{"craft", "painter"}}},
	{[]string{"printer", "print shop"}, [][2]string{{"craft", "printer"}, {"shop", "copyshop"}}},
	{[]string{"caterer", "catering company"}, [][2]string{{"craft", "caterer"}}},
	{[]string{"manufacturer", "factory"}, [][2]string{{"man_made", "works"}}},
	{[]string{"wholesaler"}, [][2]string{{"shop", "wholesale"}}},
	{[]string{"dentist", "dental practice"}, [][2]string{{"amenity", "dentist"}}},
	{[]string{"doctor", "medical practice", "gp surgery"}, [][2]string{{"amenity", "doctors"}}},
	{[]string{"clinic"}, [][2]string{{"amenity", "clinic"}}},
	{[]string{"vet", "veterinary clinic", "veterinarian"}, [][2]string{{"amenity", "veterinary"}}},
	{[]string{"pharmacy"}, [][2]string{{"amenity", "pharmacy"}}},
	{[]string{"physiotherapist", "physical therapist"}, [][2]string{{"healthcare", "physiotherapist"}}},
	{[]string{"optician", "optometrist"}, [][2]string{{"shop", "optician"}}},
	{[]string{"care home", "nursing home"}, [][2]string{{"social_facility", "nursing_home"}}},
	{[]string{"childcare", "nursery", "daycare", "kindergarten"}, [][2]string{{"amenity", "childcare"}, {"amenity", "kindergarten"}}},
	{[]string{"driving school"}, [][2]string{{"amenity", "driving_school"}}},
	{[]string{"language school"}, [][2]string{{"amenity", "language_school"}}},
	{[]string{"restaurant"}, [][2]string{{"amenity", "restaurant"}}},
	{[]string{"cafe", "coffee shop"}, [][2]string{{"amenity", "cafe"}}},
	{[]string{"hotel"}, [][2]string{{"tourism", "hotel"}}},
	{[]string{"gym", "fitness centre", "fitness center"}, [][2]string{{"leisure", "fitness_centre"}}},
	{[]string{"hairdresser", "barber"}, [][2]string{{"shop", "hairdresser"}}},
	{[]string{"beauty salon", "spa"}, [][2]string{{"shop", "beauty"}}},
	{[]string{"car repair shop", "garage", "mechanic"}, [][2]string{{"shop", "car_repair"}}},
	{[]string{"car dealer", "car dealership"}, [][2]string{{"shop", "car"}}},
	{[]string{"florist"}, [][2]string{{"shop", "florist"}}},
	{[]string{"bakery"}, [][2]string{{"shop", "bakery"}}},
	{[]string{"funeral director", "funeral home"}, [][2]string{{"shop", "funeral_directors"}}},
	{[]string{"travel agency", "travel agent"}, [][2]string{{"shop", "travel_agency"}}},
	{[]string{"self storage", "storage company"}, [][2]string{{"shop", "storage_rental"}}},
}

// errOSMBusy is what OSM answers when it is out of time. An agent gets it
// as the tool's error, so it tells the model what to do instead.
var errOSMBusy = errors.New("OpenStreetMap search is busy: try again later, or check the companies you already have")

// Search implements Searcher.
func (s *OSM) Search(ctx context.Context, query string) (Result, error) {
	res, err := s.search(ctx, query)
	// Out of time for this search, while the run itself goes on: tell the
	// model to carry on, not that a context expired.
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		err = errOSMBusy
	}
	return res, err
}

func (s *OSM) search(ctx context.Context, query string) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, s.cfg.MaxWait)
	defer cancel()
	kindName, place, ok := splitOSMQuery(query)
	if !ok {
		return Result{}, osmQueryError(query, "search for a kind of business in a place, like \"accountants in Bristol\" or \"plumbers near Austin, Texas\"")
	}
	kind, ok := findOSMKind(kindName)
	if !ok {
		return Result{}, osmQueryError(query, fmt.Sprintf("OpenStreetMap search doesn't know %q. Use one of these kinds of business, like \"accountants in Bristol\": %s", kindName, osmKindList()))
	}
	area, err := s.area(ctx, place)
	if err != nil {
		return Result{}, err
	}
	places, err := s.businesses(ctx, area.box, kind)
	if err != nil {
		return Result{}, err
	}
	return s.result(kindName, area.name, places), nil
}

// splitOSMQuery splits "accountants in Bristol" into the kind of business
// and the place, at the last " in " or " near ".
func splitOSMQuery(q string) (kind, place string, ok bool) {
	lower := strings.ToLower(q)
	at, sep := -1, ""
	for _, s := range []string{" in ", " near "} {
		if i := strings.LastIndex(lower, s); i > at {
			at, sep = i, s
		}
	}
	if at < 0 {
		return "", "", false
	}
	kind = strings.Join(strings.Fields(lower[:at]), " ")
	place = strings.TrimSpace(q[at+len(sep):])
	return kind, place, kind != "" && place != ""
}

// findOSMKind finds a kind by any of its names, singular or plural.
func findOSMKind(name string) (osmKind, bool) {
	tries := []string{name, strings.TrimSuffix(name, "s"), strings.TrimSuffix(name, "es")}
	if strings.HasSuffix(name, "ies") {
		tries = append(tries, strings.TrimSuffix(name, "ies")+"y")
	}
	for _, k := range osmKinds {
		for _, n := range k.names {
			for _, t := range tries {
				if t == n {
					return k, true
				}
			}
		}
	}
	return osmKind{}, false
}

// osmKindList is every kind's first name, for the model to choose from.
func osmKindList() string {
	names := make([]string, len(osmKinds))
	for i, k := range osmKinds {
		names[i] = k.names[0]
	}
	return strings.Join(names, ", ")
}

// osmQueryError is ErrQuery with how to ask instead: msg, and a query built
// from query's own words when it names a kind of business and a place.
func osmQueryError(query, msg string) error {
	if try, ok := suggestOSMQuery(query); ok {
		msg = fmt.Sprintf("try %q, and check the rest of the brief on the companies' websites. (%s)", try, msg)
	}
	return fmt.Errorf("%w: %s", ErrQuery, msg)
}

// osmFiller are words that may follow a kind of business without being
// part of the place, as in "dentist office Columbus Ohio".
var osmFiller = map[string]bool{
	"office": true, "offices": true, "practice": true, "practices": true, "clinic": true, "clinics": true,
	"firm": true, "firms": true, "company": true, "companies": true, "business": true, "businesses": true,
	"shop": true, "shops": true, "service": true, "services": true, "in": true, "near": true,
}

// suggestOSMQuery finds the first kind of business named in q and returns
// "<kinds> in <place>", the place being the words after it. Words before it
// ("senior dentists") describe the business, so they're left for the model
// to check on the websites.
func suggestOSMQuery(q string) (string, bool) {
	words := strings.Fields(q)
	for i := range words {
		for n := 2; n >= 1; n-- {
			if i+n > len(words) {
				continue
			}
			name := strings.ToLower(strings.Join(words[i:i+n], " "))
			if _, ok := findOSMKind(name); !ok {
				continue
			}
			rest := words[i+n:]
			for len(rest) > 0 && osmFiller[strings.ToLower(rest[0])] {
				rest = rest[1:]
			}
			if len(rest) == 0 {
				return "", false
			}
			return osmPlural(name) + " in " + strings.Join(rest, " "), true
		}
	}
	return "", false
}

// osmPlural is a kind's name in the plural, as in "dentists in Columbus".
// A name that is already plural is kept.
func osmPlural(name string) string {
	singular := false
	for _, k := range osmKinds {
		singular = singular || slices.Contains(k.names, name)
	}
	switch {
	case !singular:
		return name
	case strings.HasSuffix(name, "y") && !strings.ContainsAny(name[len(name)-2:len(name)-1], "aeiou"):
		return strings.TrimSuffix(name, "y") + "ies"
	case strings.HasSuffix(name, "s"), strings.HasSuffix(name, "sh"), strings.HasSuffix(name, "ch"), strings.HasSuffix(name, "x"):
		return name + "es"
	}
	return name + "s"
}

// osmArea is a place's bounding box (south, west, north, east), and the name
// Nominatim gave it. Overpass searches a box much faster than an area.
type osmArea struct {
	box  [4]float64
	name string
}

// The sizes of box OSM searches, in degrees. A town mapped only as a point
// gets a box about 10 km across; a box bigger than a large city's (a state
// or a country) is too slow for Overpass, so the model is asked for a town.
const (
	osmMinBox = 0.1
	osmMaxBox = 1.5
)

// area finds place with Nominatim, once per place, at most one request a
// second. A boundary (a relation or a closed way) is preferred to a point.
func (s *OSM) area(ctx context.Context, place string) (osmArea, error) {
	key := strings.ToLower(place)
	s.mu.Lock()
	if a, ok := s.areas[key]; ok {
		s.mu.Unlock()
		return a, nil
	}
	wait := time.Until(s.lastPlace.Add(s.cfg.MinInterval))
	s.lastPlace = time.Now().Add(max(wait, 0))
	s.mu.Unlock()
	if wait > 0 {
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return osmArea{}, ctx.Err()
		}
	}

	u := s.cfg.NominatimURL + "/search?" + url.Values{"q": {place}, "format": {"jsonv2"}, "limit": {"5"}}.Encode()
	body, status, _, err := s.get(ctx, http.MethodGet, u, nil)
	if err != nil {
		return osmArea{}, fmt.Errorf("finding %q on OpenStreetMap: %w", place, err)
	}
	if status != http.StatusOK {
		return osmArea{}, fmt.Errorf("finding %q on OpenStreetMap: status %d", place, status)
	}
	var found []struct {
		OSMType     string   `json:"osm_type"`
		Name        string   `json:"name"`
		BoundingBox []string `json:"boundingbox"` // south, north, west, east
	}
	if err := json.Unmarshal(body, &found); err != nil {
		return osmArea{}, fmt.Errorf("finding %q on OpenStreetMap: %w", place, err)
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].OSMType != "node" && found[j].OSMType == "node" })
	for _, f := range found {
		box, ok := parseBox(f.BoundingBox)
		if !ok {
			continue
		}
		if box[2]-box[0] > osmMaxBox || box[3]-box[1] > osmMaxBox {
			return osmArea{}, fmt.Errorf("%q is too big to search on OpenStreetMap: name a town or city in it", place)
		}
		a := osmArea{box: box, name: f.Name}
		if a.name == "" {
			a.name = place
		}
		s.mu.Lock()
		s.areas[key] = a
		s.mu.Unlock()
		return a, nil
	}
	return osmArea{}, fmt.Errorf("OpenStreetMap has no town or city called %q: name one, like \"Bristol\" or \"Austin, Texas\"", place)
}

// parseBox turns Nominatim's bounding box (south, north, west, east, as
// strings) into south, west, north, east, at least osmMinBox across.
func parseBox(bb []string) ([4]float64, bool) {
	if len(bb) != 4 {
		return [4]float64{}, false
	}
	var v [4]float64
	for i, s := range bb {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return [4]float64{}, false
		}
		v[i] = f
	}
	south, north, west, east := v[0], v[1], v[2], v[3]
	if north < south || east < west {
		return [4]float64{}, false
	}
	if pad := (osmMinBox - (north - south)) / 2; pad > 0 {
		south, north = south-pad, north+pad
	}
	if pad := (osmMinBox - (east - west)) / 2; pad > 0 {
		west, east = west-pad, east+pad
	}
	return [4]float64{south, west, north, east}, true
}

// osmPlace is a business Overpass found, with the tags OSM uses.
type osmPlace struct {
	Tags map[string]string `json:"tags"`
}

// businesses lists the businesses of kind in area that have a website.
func (s *OSM) businesses(ctx context.Context, box [4]float64, kind osmKind) ([]osmPlace, error) {
	bbox := fmt.Sprintf("%.6f,%.6f,%.6f,%.6f", box[0], box[1], box[2], box[3])
	var q strings.Builder
	q.WriteString("[out:json][timeout:25];(")
	for _, t := range kind.tags {
		for _, site := range []string{"website", "contact:website"} {
			fmt.Fprintf(&q, "nwr[%q=%q][%q][\"name\"](%s);", t[0], t[1], site, bbox)
		}
	}
	// Chains share a website, so ask for more than MaxResults; result drops repeats.
	fmt.Fprintf(&q, ");out tags %d;", s.cfg.MaxResults*5)
	form := url.Values{"data": {q.String()}}.Encode()

	// Try each Overpass server in turn, twice round. Anything but an answer
	// counts as busy: 429, 5xx, a timeout, or a 200 with an HTML error page
	// (a broken instance answers that way). Only a 400, a bad query, stops.
	wait := s.cfg.RetryWait
	for round := 1; round <= 2; round++ {
		for _, u := range s.cfg.OverpassURLs {
			body, status, retryAfter, err := s.get(ctx, http.MethodPost, u, strings.NewReader(form))
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if err == nil && status == http.StatusOK {
				var out struct {
					Elements []osmPlace `json:"elements"`
					Remark   string     `json:"remark"`
				}
				// A query that timed out or ran out of memory still answers 200, with
				// what it had (often nothing) and the error in "remark".
				if json.Unmarshal(body, &out) == nil && !strings.Contains(out.Remark, "error") {
					return out.Elements, nil
				}
			}
			if err == nil && status == http.StatusBadRequest {
				return nil, fmt.Errorf("OpenStreetMap search failed: Overpass refused the query")
			}
			wait = max(wait, min(retryAfter, 30*time.Second))
		}
		if round == 2 {
			break
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, errOSMBusy
}

// get makes a request with the agent's User-Agent, and reads at most 5 MB.
func (s *OSM) get(ctx context.Context, method, u string, body io.Reader) ([]byte, int, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, 0, 0, err
	}
	req.Header.Set("User-Agent", s.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, 0, 0, err
	}
	defer resp.Body.Close()
	var retryAfter time.Duration
	if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
		retryAfter = time.Duration(secs) * time.Second
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	return data, resp.StatusCode, retryAfter, err
}

// result lists each business once per website, with only its name, domain
// and town: OpenStreetMap also holds phone numbers and emails, which the
// model doesn't need and never gets.
func (s *OSM) result(kind, place string, places []osmPlace) Result {
	type found struct{ name, domain, town, site string }
	var list []found
	seen := map[string]bool{}
	for _, p := range places {
		name := strings.TrimSpace(p.Tags["name"])
		site := p.Tags["website"]
		if site == "" {
			site = p.Tags["contact:website"]
		}
		site, domain, ok := siteDomain(site)
		if name == "" || !ok || seen[domain] {
			continue
		}
		seen[domain] = true
		town := p.Tags["addr:city"]
		if town == "" {
			town = p.Tags["addr:town"]
		}
		list = append(list, found{name, domain, town, site})
	}
	sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].name) < strings.ToLower(list[j].name) })
	if len(list) > s.cfg.MaxResults {
		list = list[:s.cfg.MaxResults]
	}

	var b strings.Builder
	if len(list) == 0 {
		fmt.Fprintf(&b, "OpenStreetMap lists no %s with a website in %s. Try a nearby town or city, or another kind of business.", kind, place)
		return Result{Answer: b.String()}
	}
	fmt.Fprintf(&b, "Businesses on OpenStreetMap listed as %s in %s, with a website:\n", kind, place)
	res := Result{}
	for _, f := range list {
		fmt.Fprintf(&b, "- %s, %s", f.name, f.domain)
		if f.town != "" {
			fmt.Fprintf(&b, ", %s", f.town)
		}
		b.WriteString("\n")
		res.Sources = append(res.Sources, Source{Title: f.domain, URL: f.site})
	}
	b.WriteString("Data © OpenStreetMap contributors (ODbL).")
	res.Answer = b.String()
	return res
}

// siteDomain checks a website tag and returns it as an http(s) URL with its
// domain (without "www."). Tags often leave out the scheme.
func siteDomain(site string) (string, string, bool) {
	site = strings.TrimSpace(strings.SplitN(site, ";", 2)[0])
	if site == "" {
		return "", "", false
	}
	if !strings.Contains(site, "://") {
		site = "https://" + site
	}
	u, err := url.Parse(site)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.Contains(u.Hostname(), ".") {
		return "", "", false
	}
	return u.String(), strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."), true
}
