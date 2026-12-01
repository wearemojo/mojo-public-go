//nolint:gocritic // omitempty required for the Flex API
package flex

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/wearemojo/mojo-public-go/lib/httpclient"
	"github.com/wearemojo/mojo-public-go/lib/jsonclient"
	"github.com/wearemojo/mojo-public-go/lib/secret"
)

const baseURL = "https://api.withflex.com"

type Client struct {
	client *jsonclient.Client
}

func NewClient(ctx context.Context, apiKeySecretID string) (*Client, error) {
	if _, err := secret.Get(ctx, apiKeySecretID); err != nil {
		return nil, err
	}

	return &Client{
		client: jsonclient.NewClient(
			baseURL,
			httpclient.NewClient(15*time.Second, roundTripper{apiKeySecretID}),
		),
	}, nil
}

type CreateCheckoutSessionRequest struct {
	CheckoutSession CheckoutSessionParams `json:"checkout_session"`
}

type CheckoutSessionParams struct {
	CancelURL                 string            `json:"cancel_url"`
	ClientReferenceID         string            `json:"client_reference_id,omitempty"`
	Defaults                  *Defaults         `json:"defaults,omitempty"`
	LineItems                 []LineItem        `json:"line_items"`
	Metadata                  map[string]string `json:"metadata,omitempty"`
	Mode                      string            `json:"mode"`
	ShippingAddressCollection bool              `json:"shipping_address_collection,omitempty"`
	SubscriptionData          *SubscriptionData `json:"subscription_data,omitempty"`
	SuccessURL                string            `json:"success_url"`
}

type SubscriptionData struct {
	TrialPeriodDays *int `json:"trial_period_days,omitempty"`
}

type Defaults struct {
	Email string `json:"email,omitempty"`
}

type LineItem struct {
	Price     string     `json:"price,omitempty"`
	PriceData *PriceData `json:"price_data,omitempty"`
	Quantity  int        `json:"quantity"`
}

type PriceData struct {
	Product    string     `json:"product"`
	UnitAmount int64      `json:"unit_amount"`
	Recurring  *Recurring `json:"recurring,omitempty"`
}

type Recurring struct {
	Interval      string `json:"interval"`
	IntervalCount int    `json:"interval_count,omitzero"`
}

type CheckoutSession struct {
	CheckoutSessionID string  `json:"checkout_session_id"`
	Customer          *string `json:"customer"`
	ExpiresAt         int64   `json:"expires_at"`
	RedirectURL       string  `json:"redirect_url"`
	Status            string  `json:"status"`
	Subscription      *string `json:"subscription"`
}

type checkoutSessionResponse struct {
	CheckoutSession *CheckoutSession `json:"checkout_session"`
}

func (c *Client) CreateCheckoutSession(ctx context.Context, req *CreateCheckoutSessionRequest) (*CheckoutSession, error) {
	var res checkoutSessionResponse
	if err := c.client.Do(ctx, "POST", "/v1/checkout/sessions", nil, req, &res); err != nil {
		return nil, err
	}
	return res.CheckoutSession, nil
}

func (c *Client) GetCheckoutSession(ctx context.Context, sessionID string) (*CheckoutSession, error) {
	var res checkoutSessionResponse
	if err := c.client.Do(ctx, "GET", fmt.Sprintf("/v1/checkout/sessions/%s", sessionID), nil, nil, &res); err != nil {
		return nil, err
	}
	return res.CheckoutSession, nil
}

type Subscription struct {
	SubscriptionID string             `json:"subscription_id"`
	Metadata       map[string]string  `json:"metadata"`
	Status         SubscriptionStatus `json:"status"`
	Items          []SubscriptionItem `json:"items"`
}

type SubscriptionStatus string

const (
	SubscriptionStatusActive            SubscriptionStatus = "active"
	SubscriptionStatusCanceled          SubscriptionStatus = "canceled"
	SubscriptionStatusIncomplete        SubscriptionStatus = "incomplete"
	SubscriptionStatusIncompleteExpired SubscriptionStatus = "incomplete_expired"
	SubscriptionStatusPastDue           SubscriptionStatus = "past_due"
	SubscriptionStatusTrialing          SubscriptionStatus = "trialing"
	SubscriptionStatusUnpaid            SubscriptionStatus = "unpaid"
)

type SubscriptionItem struct {
	Price *Price `json:"price"`
}

type Price struct {
	ID         string     `json:"id"`
	UnitAmount int64      `json:"unit_amount"`
	Recurring  *Recurring `json:"recurring"`
}

type subscriptionResponse struct {
	Subscription *Subscription `json:"subscription"`
}

func (c *Client) GetSubscription(ctx context.Context, subscriptionID string) (*Subscription, error) {
	params := url.Values{"expand[]": []string{"items.price"}}
	var res subscriptionResponse
	if err := c.client.Do(ctx, "GET", fmt.Sprintf("/v1/subscriptions/%s", subscriptionID), params, nil, &res); err != nil {
		return nil, err
	}
	return res.Subscription, nil
}

type UpdatePaymentMethodURL struct {
	URL string `json:"url"`
}

func (c *Client) CreateUpdatePaymentMethodURL(ctx context.Context, subscriptionID string) (*UpdatePaymentMethodURL, error) {
	var res UpdatePaymentMethodURL
	// Flex rejects an empty body, so send an empty object
	if err := c.client.Do(ctx, "POST", fmt.Sprintf("/v1/subscriptions/%s/update_payment_method_url", subscriptionID), nil, struct{}{}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

type CancelSubscriptionRequest struct {
	Subscription CancelSubscriptionParams `json:"subscription"`
}

type CancelSubscriptionParams struct {
	CancelAtPeriodEnd bool `json:"cancel_at_period_end"`
}

func (c *Client) CancelSubscription(ctx context.Context, subscriptionID string, req *CancelSubscriptionRequest) (*Subscription, error) {
	var res subscriptionResponse
	if err := c.client.Do(ctx, "DELETE", fmt.Sprintf("/v1/subscriptions/%s", subscriptionID), nil, req, &res); err != nil {
		return nil, err
	}
	return res.Subscription, nil
}

type subscriptionsResponse struct {
	Subscriptions []Subscription `json:"subscriptions"`
}

// maxListLimit is the largest page Flex returns
const maxListLimit = 100

// Flex returns no "has more" flag, so a page shorter than the limit is the last
func (c *Client) ListCustomerSubscriptions(ctx context.Context, customerID string) ([]Subscription, error) {
	var subscriptions []Subscription
	params := url.Values{"customer": []string{customerID}, "limit": []string{strconv.Itoa(maxListLimit)}}
	for {
		var res subscriptionsResponse
		if err := c.client.Do(ctx, "GET", "/v1/subscriptions", params, nil, &res); err != nil {
			return nil, err
		}
		subscriptions = append(subscriptions, res.Subscriptions...)
		if len(res.Subscriptions) < maxListLimit {
			return subscriptions, nil
		}
		params.Set("starting_after", res.Subscriptions[len(res.Subscriptions)-1].SubscriptionID)
	}
}
