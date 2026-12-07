package pricing

import (
	"context"
	"fmt"

	"example.com/order-service/internal/order"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	UnimplementedPricingServiceServer
}

func (Server) CalculateTotal(ctx context.Context, request *CalculateTotalRequest) (*CalculateTotalResponse, error) {
	items := make([]Item, 0, len(request.GetItems()))
	for _, line := range request.GetItems() {
		items = append(items, Item{Quantity: line.GetQuantity(), Price: line.GetPrice()})
	}

	total, err := (LocalCalculator{}).Total(ctx, items)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return &CalculateTotalResponse{TotalPrice: total}, nil
}

type GRPCCalculator struct {
	client PricingServiceClient
}

func NewGRPCCalculator(connection grpc.ClientConnInterface) *GRPCCalculator {
	return &GRPCCalculator{client: NewPricingServiceClient(connection)}
}

func (c *GRPCCalculator) Total(ctx context.Context, items []Item) (int64, error) {
	request := &CalculateTotalRequest{Items: make([]*LineItem, 0, len(items))}
	for _, item := range items {
		request.Items = append(request.Items, &LineItem{Quantity: item.Quantity, Price: item.Price})
	}

	response, err := c.client.CalculateTotal(ctx, request)
	if status.Code(err) == codes.InvalidArgument {
		return 0, order.ErrInvalidOrder
	}
	if err != nil {
		return 0, fmt.Errorf("calculate total through pricing service: %w", err)
	}
	return response.GetTotalPrice(), nil
}
