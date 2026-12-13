package repository

import (
	"context"
	"personal-finance/adapter/config"
	"personal-finance/core/domain"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type FixedExpenseRepository struct {
	db *mongo.Collection
}

func NewFixedExpenseRepository(db *mongo.Database, config *config.DB) *FixedExpenseRepository {
	return &FixedExpenseRepository{
		db.Collection(config.FixedExpenses),
	}
}

func (fr *FixedExpenseRepository) GetFixedExpensesByUserId(ctx context.Context, userId string) ([]domain.FixedExpense, error) {

	expenses := []domain.FixedExpense{}

	// by due day (expenses without a day go first, since due_day is 0), then by name
	findOptions := options.Find().SetSort(bson.D{
		{Key: "due_day", Value: 1},
		{Key: "name", Value: 1},
	})

	cursor, err := fr.db.Find(ctx, bson.M{"user_id": userId}, findOptions)
	if err != nil {
		return nil, err
	}

	defer cursor.Close(ctx)

	for cursor.Next(ctx) {
		var expense domain.FixedExpense
		if err := cursor.Decode(&expense); err != nil {
			return nil, err
		}
		expenses = append(expenses, expense)
	}

	if err := cursor.Err(); err != nil {
		return nil, err
	}

	return expenses, nil
}

func (fr *FixedExpenseRepository) GetFixedExpenseById(ctx context.Context, id string) (*domain.FixedExpense, error) {

	var expense domain.FixedExpense

	objectId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}

	if err := fr.db.FindOne(ctx, bson.M{"_id": objectId}).Decode(&expense); err != nil {
		return nil, err
	}

	return &expense, nil
}

func (fr *FixedExpenseRepository) CreateFixedExpense(ctx context.Context, expense *domain.FixedExpense) (*domain.FixedExpense, error) {

	expense.ID = ""

	result, err := fr.db.InsertOne(ctx, expense)
	if err != nil {
		return nil, err
	}

	expense.ID = result.InsertedID.(primitive.ObjectID).Hex()

	return expense, nil
}

func (fr *FixedExpenseRepository) UpdateFixedExpense(ctx context.Context, id string, expense *domain.FixedExpense) (*domain.FixedExpense, error) {

	objectId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}

	// paid is not set here: it only changes through SetPaid and ResetPaid
	update := bson.M{"$set": bson.M{
		"name":        expense.Name,
		"amount":      expense.Amount,
		"due_day":     expense.DueDay,
		"description": expense.Description,
		"updated_at":  expense.UpdatedAt,
	}}

	result, err := fr.db.UpdateOne(ctx, bson.M{"_id": objectId}, update)
	if err != nil {
		return nil, err
	}

	if result.MatchedCount == 0 {
		return nil, domain.ErrDataNotFound
	}

	expense.ID = id

	return expense, nil
}

func (fr *FixedExpenseRepository) SetPaid(ctx context.Context, id string, paid bool) error {

	objectId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return err
	}

	update := bson.M{"$set": bson.M{"paid": paid, "updated_at": time.Now()}}

	result, err := fr.db.UpdateOne(ctx, bson.M{"_id": objectId}, update)
	if err != nil {
		return err
	}

	if result.MatchedCount == 0 {
		return domain.ErrDataNotFound
	}

	return nil
}

func (fr *FixedExpenseRepository) ResetPaid(ctx context.Context, userId string) error {

	update := bson.M{"$set": bson.M{"paid": false, "updated_at": time.Now()}}

	_, err := fr.db.UpdateMany(ctx, bson.M{"user_id": userId, "paid": true}, update)
	return err
}

func (fr *FixedExpenseRepository) DeleteFixedExpense(ctx context.Context, id string) error {

	objectId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return err
	}

	result, err := fr.db.DeleteOne(ctx, bson.M{"_id": objectId})
	if err != nil {
		return err
	}

	if result.DeletedCount == 0 {
		return domain.ErrDataNotFound
	}

	return nil
}

func (fr *FixedExpenseRepository) DeleteFixedExpensesByUserId(ctx context.Context, userId string) error {

	_, err := fr.db.DeleteMany(ctx, bson.M{"user_id": userId})
	return err
}
