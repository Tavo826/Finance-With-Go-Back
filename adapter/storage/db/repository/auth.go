package repository

import (
	"context"
	"errors"
	"personal-finance/adapter/config"
	"personal-finance/core/domain"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type AuthRepository struct {
	db *mongo.Collection
}

func NewAuthRepository(db *mongo.Database, config *config.DB) *AuthRepository {
	return &AuthRepository{
		db.Collection(config.Users),
	}
}

func (ar *AuthRepository) GetUserById(ctx context.Context, id string) (*domain.User, error) {

	var user domain.User
	objectId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}

	if err := ar.db.FindOne(ctx, bson.M{"_id": objectId}).Decode(&user); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, domain.ErrDataNotFound
		}
		return nil, err
	}

	return &user, nil
}

func (ar *AuthRepository) CreateUser(ctx context.Context, user *domain.User) (*domain.User, error) {

	result, err := ar.db.InsertOne(ctx, user)

	if err != nil {
		return nil, err
	}

	user.ID = result.InsertedID.(primitive.ObjectID).Hex()

	return user, nil
}

func (ar *AuthRepository) UpdateUser(ctx context.Context, id string, updatedUser *domain.User) (*domain.User, error) {

	objectId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}

	update := bson.M{"$set": updatedUser}

	result, err := ar.db.UpdateOne(ctx, bson.M{"_id": objectId}, update)
	if err != nil {
		return nil, err
	}

	if result.MatchedCount == 0 {
		return nil, domain.ErrDataNotFound
	}

	updatedUser.ID = id

	return updatedUser, nil
}

func (ar *AuthRepository) GetUserByEmail(ctx context.Context, email string) (*domain.User, error) {

	var user domain.User

	if err := ar.db.FindOne(ctx, bson.M{"email": email}).Decode(&user); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, domain.ErrDataNotFound
		}
		return nil, err
	}

	return &user, nil
}

func (ar *AuthRepository) DeleteUser(ctx context.Context, id string) error {

	objectId, err := primitive.ObjectIDFromHex(id)

	if err != nil {
		return err
	}

	result, err := ar.db.DeleteOne(ctx, bson.M{"_id": objectId})

	if err != nil {
		return err
	}

	if result.DeletedCount == 0 {
		return domain.ErrDataNotFound
	}

	return nil
}

// The pending reset lives in the user document under "password_reset". It is not part
// of domain.User, so UpdateUser never overwrites it and no response exposes it.

func (ar *AuthRepository) SavePasswordReset(ctx context.Context, userId string, reset *domain.PasswordReset, notAfter time.Time) (bool, error) {

	objectId, err := primitive.ObjectIDFromHex(userId)
	if err != nil {
		return false, err
	}

	// also matches users without a pending reset
	filter := bson.M{
		"_id":                         objectId,
		"password_reset.requested_at": bson.M{"$not": bson.M{"$gt": notAfter}},
	}

	result, err := ar.db.UpdateOne(ctx, filter, bson.M{"$set": bson.M{"password_reset": reset}})
	if err != nil {
		return false, err
	}

	return result.MatchedCount > 0, nil
}

func (ar *AuthRepository) DeletePasswordReset(ctx context.Context, userId string) error {

	objectId, err := primitive.ObjectIDFromHex(userId)
	if err != nil {
		return err
	}

	_, err = ar.db.UpdateOne(ctx, bson.M{"_id": objectId}, bson.M{"$unset": bson.M{"password_reset": ""}})

	return err
}

func (ar *AuthRepository) ResetPassword(ctx context.Context, tokenHash string, hashedPassword string, now time.Time) error {

	filter := bson.M{
		"password_reset.token_hash": tokenHash,
		"password_reset.expires_at": bson.M{"$gt": now},
	}

	// "updatedat" is the name the driver gives to domain.User.UpdatedAt, which has no bson tag
	update := bson.M{
		"$set":   bson.M{"password": hashedPassword, "updatedat": now},
		"$unset": bson.M{"password_reset": ""},
	}

	result, err := ar.db.UpdateOne(ctx, filter, update)
	if err != nil {
		return err
	}

	if result.MatchedCount == 0 {
		return domain.ErrInvalidResetToken
	}

	return nil
}
