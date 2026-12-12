package repository

import (
	"context"
	"personal-finance/adapter/config"
	"personal-finance/core/domain"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type DebtRepository struct {
	db *mongo.Collection
}

func NewDebtRepository(db *mongo.Database, config *config.DB) *DebtRepository {
	return &DebtRepository{
		db.Collection(config.Debts),
	}
}

func (dr *DebtRepository) GetDebtsByUserId(ctx context.Context, userId string, status string) ([]domain.Debt, error) {

	debts := []domain.Debt{}

	filter := bson.M{
		"user_id": userId,
	}

	if status != "" {
		filter["status"] = status
	}

	// active debts first, then the most recent
	findOptions := options.Find().SetSort(bson.D{
		{Key: "status", Value: 1},
		{Key: "created_at", Value: -1},
	})

	cursor, err := dr.db.Find(ctx, filter, findOptions)
	if err != nil {
		return nil, err
	}

	defer cursor.Close(ctx)

	for cursor.Next(ctx) {
		var debt domain.Debt
		if err := cursor.Decode(&debt); err != nil {
			return nil, err
		}
		debts = append(debts, debt)
	}

	if err := cursor.Err(); err != nil {
		return nil, err
	}

	return debts, nil
}

func (dr *DebtRepository) GetDebtById(ctx context.Context, id string) (*domain.Debt, error) {

	var debt domain.Debt

	objectId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}

	if err := dr.db.FindOne(ctx, bson.M{"_id": objectId}).Decode(&debt); err != nil {
		return nil, err
	}

	return &debt, nil
}

func (dr *DebtRepository) CreateDebt(ctx context.Context, debt *domain.Debt) (*domain.Debt, error) {

	debt.ID = ""

	result, err := dr.db.InsertOne(ctx, debt)
	if err != nil {
		return nil, err
	}

	debt.ID = result.InsertedID.(primitive.ObjectID).Hex()

	return debt, nil
}

func (dr *DebtRepository) UpdateDebt(ctx context.Context, id string, updatedDebt *domain.Debt) (*domain.Debt, error) {

	objectId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}

	// _id is immutable, so the fields are set explicitly
	update := bson.M{"$set": bson.M{
		"user_id":         updatedDebt.UserId,
		"person_business": updatedDebt.PersonOrBusiness,
		"direction":       updatedDebt.Direction,
		"initial_amount":  updatedDebt.InitialAmount,
		"balance":         updatedDebt.Balance,
		"status":          updatedDebt.Status,
		"description":     updatedDebt.Description,
		"created":         updatedDebt.CreatedAtString,
		"created_at":      updatedDebt.CreatedAt,
		"updated_at":      updatedDebt.UpdatedAt,
	}}

	result, err := dr.db.UpdateOne(ctx, bson.M{"_id": objectId}, update)
	if err != nil {
		return nil, err
	}

	if result.MatchedCount == 0 {
		return nil, domain.ErrDataNotFound
	}

	updatedDebt.ID = id

	return updatedDebt, nil
}

func (dr *DebtRepository) DeleteDebt(ctx context.Context, id string) error {

	objectId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return err
	}

	result, err := dr.db.DeleteOne(ctx, bson.M{"_id": objectId})
	if err != nil {
		return err
	}

	if result.DeletedCount == 0 {
		return domain.ErrDataNotFound
	}

	return nil
}

func (dr *DebtRepository) DeleteDebtsByUserId(ctx context.Context, userId string) error {

	_, err := dr.db.DeleteMany(ctx, bson.M{"user_id": userId})
	if err != nil {
		return err
	}

	return nil
}
