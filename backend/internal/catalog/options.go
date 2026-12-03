package catalog

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	slugPattern   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	regionPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)
)

type listOptions struct {
	query       string
	platforms   []string
	regions     []string
	minPrice    *int32
	maxPrice    *int32
	sort        string
	defaultSort bool
	page        int32
	limit       int32
}

func parseListOptions(rawQuery string) (listOptions, error) {
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return listOptions{}, errors.New("invalid query string")
	}
	for name, items := range values {
		switch name {
		case "platform", "region":
		case "q", "min_price", "max_price", "sort", "page", "limit":
			if len(items) != 1 {
				return listOptions{}, fmt.Errorf("%s may only be specified once", name)
			}
		default:
			return listOptions{}, errors.New("unknown query parameter")
		}
	}

	options := listOptions{
		query:       strings.TrimSpace(values.Get("q")),
		platforms:   values["platform"],
		regions:     values["region"],
		sort:        values.Get("sort"),
		defaultSort: !values.Has("sort"),
	}
	if !utf8.ValidString(options.query) || strings.ContainsRune(options.query, 0) || utf8.RuneCountInString(options.query) > 200 {
		return listOptions{}, errors.New("q must be valid text up to 200 characters")
	}
	for i, platform := range options.platforms {
		options.platforms[i] = strings.ToLower(strings.TrimSpace(platform))
		if !slugPattern.MatchString(options.platforms[i]) {
			return listOptions{}, errors.New("invalid platform")
		}
	}
	for i, region := range options.regions {
		options.regions[i] = strings.ToUpper(strings.TrimSpace(region))
		if !regionPattern.MatchString(options.regions[i]) {
			return listOptions{}, errors.New("invalid region")
		}
	}

	if options.defaultSort {
		options.sort = "popularity"
		if options.query != "" {
			options.sort = "relevance"
		}
	}
	switch options.sort {
	case "popularity", "relevance", "price_asc", "price_desc", "name_asc":
	default:
		return listOptions{}, errors.New("invalid sort")
	}

	options.minPrice, err = parseInteger(values, "min_price", 0)
	if err != nil {
		return listOptions{}, err
	}
	options.maxPrice, err = parseInteger(values, "max_price", 0)
	if err != nil {
		return listOptions{}, err
	}
	if options.minPrice != nil && options.maxPrice != nil && *options.minPrice > *options.maxPrice {
		return listOptions{}, errors.New("min_price must not exceed max_price")
	}

	page, err := parseInteger(values, "page", 1)
	if err != nil {
		return listOptions{}, err
	}
	limit, err := parseInteger(values, "limit", 1)
	if err != nil {
		return listOptions{}, err
	}

	options.page = 1
	if page != nil {
		options.page = *page
	}
	options.limit = 20
	if limit != nil {
		if *limit > 100 {
			return listOptions{}, errors.New("limit must not exceed 100")
		}
		options.limit = *limit
	}
	return options, nil
}

func parseInteger(values url.Values, name string, minimum int32) (*int32, error) {
	if !values.Has(name) {
		return nil, nil
	}
	number, err := strconv.ParseUint(values.Get(name), 10, 31)
	if err != nil || number < uint64(minimum) {
		return nil, fmt.Errorf("%s must be an integer from %d to 2147483647", name, minimum)
	}
	value := int32(number)
	return &value, nil
}
