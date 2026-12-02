package ista_test

import (
	"context"
	"errors"
	"fmt"
	"time"

	ista "github.com/NiekNijland/ista-go"
	"github.com/NiekNijland/ista-go/istatest"
)

func ExampleNew() {
	client, err := ista.New("your@email.com", "your-password",
		ista.WithMaxRetries(2),
		ista.WithRequestDelay(250*time.Millisecond),
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(client.Config().MaxRetries)
	// Output: 2
}

func ExampleIsNotReady() {
	fake := istatest.NewFakeClient().ShouldFail(&ista.Error{
		Kind:    ista.KindNotReady,
		Message: "Ista MonthValues request failed with HTTP 425.",
		Status:  425,
		Step:    "MonthValues",
	})

	_, err := fake.GetMonthlyConsumption(context.Background(), "CUST-12345")

	fmt.Println(ista.IsNotReady(err), ista.IsNotFound(err))
	// Output: true false
}

func ExampleWithTransport() {
	transport := istatest.NewFakeTransport().PushError(errors.New("connection refused"))

	client, err := ista.New("your@email.com", "your-password",
		ista.WithTransport(transport),
		ista.WithClock(istatest.NewFakeClock()),
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	_, err = client.GetUserValues(context.Background())

	fmt.Println(err)
	// Output: Ista login page request failed: connection refused
}
