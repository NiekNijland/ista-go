package istatest_test

import (
	"context"
	"fmt"

	ista "github.com/NiekNijland/ista-go"
	"github.com/NiekNijland/ista-go/istatest"
)

func ExampleFakeClient() {
	fake := istatest.NewFakeClient().SeedUserValuesResult(istatest.UserValuesResult())

	var client ista.Ista = fake

	result, err := client.GetUserValues(context.Background())
	if err != nil {
		fmt.Println(err)

		return
	}

	service := result.Customers[0].Consumption.Services[0]

	fmt.Println(service.TotalNow, service.TotalPrevious, len(fake.RecordedCalls()))
	// Output: 250 230 1
}
