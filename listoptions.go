package cove

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// ListOptions pages, orders and searches a list. The zero value is the first
// page, as large as the list allows, in an order that does not shift while
// you write. An option the list does not have is refused; see
// docs/usage.md#pages-order-and-search.
type ListOptions struct {
	Page    int    // 1-based; 0 is the first
	PerPage int    // 0 is the most the list gives; more than that is refused
	Sort    string // Cove's name for the order; one it does not know is not refused
	Desc    bool
	Query   string // Cove's text search
	Seed    int    // of the Sort "random": the same for every page
}

// listRules is what a list can do.
type listRules struct {
	max            int
	sort           string // the order when none is asked for
	noSort, noDesc bool
	noQuery        bool
	noRandom       bool
	descSorted     bool // Desc needs a Sort: the default order ignores it
}

var entityList = listRules{max: MaxPerPage, sort: "created_at"}

// resolve fills in the defaults and refuses what the list would ignore.
func (o ListOptions) resolve(r listRules) (ListOptions, error) {
	switch {
	case o.Page < 0 || o.PerPage < 0:
		return o, errors.New("cove: a page and its size cannot be negative")
	case o.PerPage > r.max:
		return o, fmt.Errorf("cove: this list gives at most %d a page", r.max)
	case r.noSort && (o.Sort != "" || o.Seed != 0):
		return o, errors.New("cove: this list has no ListOptions.Sort")
	case (r.noSort || r.noDesc) && o.Desc:
		return o, errors.New("cove: this list has no ListOptions.Desc")
	case r.noQuery && o.Query != "":
		return o, errors.New("cove: this list has no ListOptions.Query")
	case r.noRandom && (o.Seed != 0 || o.Sort == "random"):
		return o, errors.New("cove: this list has no random order")
	case r.descSorted && o.Desc && o.Sort == "":
		return o, errors.New("cove: ListOptions.Desc needs a Sort here")
	case o.Seed != 0 && o.Sort != "random":
		return o, errors.New(`cove: ListOptions.Seed is for the Sort "random"`)
	case o.Query != "" && strings.TrimSpace(o.Query) == "", o.Sort != "" && strings.TrimSpace(o.Sort) == "":
		return o, errors.New("cove: a blank ListOptions.Query or Sort")
	}
	o.Page = max(o.Page, 1)
	if o.PerPage == 0 {
		o.PerPage = r.max
	}
	if o.Sort == "" {
		o.Sort = r.sort
	}
	return o, nil
}

// values is o for a list read with GET.
func (o ListOptions) values(r listRules) (url.Values, error) {
	o, err := o.resolve(r)
	if err != nil {
		return nil, err
	}
	v := url.Values{"page": {strconv.Itoa(o.Page)}, "perPage": {strconv.Itoa(o.PerPage)}}
	setValues(v, map[string]string{"q": o.Query, "sort": o.Sort})
	setID(v, "seed", o.Seed)
	switch {
	case o.Desc:
		v.Set("direction", "desc")
	case o.Sort != "" && !r.noDesc:
		v.Set("direction", "asc") // not every list's default
	}
	return v, nil
}

// find is o for a list read with POST.
func (o ListOptions) find(r listRules) (findFilter, error) {
	o, err := o.resolve(r)
	f := findFilter{Query: o.Query, Page: o.Page, PerPage: o.PerPage, Sort: o.Sort, Direction: "asc", Seed: o.Seed}
	if o.Desc {
		f.Direction = "desc"
	}
	return f, err
}
