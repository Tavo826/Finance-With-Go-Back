package repository

import (
	"context"
	"personal-finance/adapter/config"
	"personal-finance/core/domain"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

type TransactionRepository struct {
	db *mongo.Collection
	// originCollection is the collection joined to fill origin and destination
	originCollection string
}

func NewTransactionRepository(db *mongo.Database, config *config.DB) *TransactionRepository {
	return &TransactionRepository{
		db:               db.Collection(config.Transactions),
		originCollection: config.Origin,
	}
}

// joinOriginStages left-joins the origin referenced by idField (a hex string,
// possibly missing or empty) and stores it as a single object in asField, or
// null when there is none.
func (tr *TransactionRepository) joinOriginStages(idField, asField string) []bson.D {

	tempField := asField + "_object_id"

	return []bson.D{

		// id string to ObjectId (null when missing or empty)
		{{Key: "$addFields", Value: bson.D{
			{Key: tempField, Value: bson.D{
				{Key: "$cond", Value: bson.A{
					bson.D{{Key: "$and", Value: bson.A{
						bson.D{{Key: "$ifNull", Value: bson.A{"$" + idField, false}}},
						bson.D{{Key: "$ne", Value: bson.A{"$" + idField, ""}}},
					}}},
					bson.D{{Key: "$toObjectId", Value: "$" + idField}},
					nil,
				}},
			}},
		}}},

		// Left join origins
		{{Key: "$lookup", Value: bson.D{
			{Key: "from", Value: tr.originCollection},
			{Key: "localField", Value: tempField},
			{Key: "foreignField", Value: "_id"},
			{Key: "as", Value: asField},
		}}},

		// Array to object
		{{Key: "$addFields", Value: bson.D{
			{Key: asField, Value: bson.D{
				{Key: "$cond", Value: bson.A{
					bson.D{{Key: "$gt", Value: bson.A{bson.D{{Key: "$size", Value: "$" + asField}}, 0}}},
					bson.D{{Key: "$arrayElemAt", Value: bson.A{"$" + asField, 0}}},
					nil,
				}},
			}},
		}}},

		// Clear temporal field
		{{Key: "$unset", Value: tempField}},
	}
}

// buildPipeline filters with match, joins the origin and the destination (for
// exchanges) and then appends the given stages (sorting, pagination...).
func (tr *TransactionRepository) buildPipeline(match any, tail ...bson.D) mongo.Pipeline {

	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: match}},
	}

	pipeline = append(pipeline, tr.joinOriginStages("origin_id", "origin")...)
	pipeline = append(pipeline, tr.joinOriginStages("destination_id", "destination")...)
	pipeline = append(pipeline, tail...)

	return pipeline
}

// newestFirstPage orders by creation date DESC and returns the requested page.
func newestFirstPage(page, limit uint64) []bson.D {
	return []bson.D{
		{{Key: "$sort", Value: bson.D{{Key: "created_at", Value: -1}}}},
		{{Key: "$skip", Value: int64((page - 1) * limit)}},
		{{Key: "$limit", Value: int64(limit)}},
	}
}

func (tr *TransactionRepository) GetTransactionsByUserId(
	ctx context.Context,
	page, limit uint64,
	userId string,
) ([]domain.Transaction, int64, int, error) {

	userFilter := bson.M{"user_id": userId}

	pipeline := tr.buildPipeline(userFilter, newestFirstPage(page, limit)...)

	return tr.findtransactionUsingPipeline(ctx, pipeline, userFilter, limit)
}

func (tr *TransactionRepository) GetTransactionsByDate(
	ctx context.Context,
	userId string,
	page, limit uint64,
	year int,
	month int,
) ([]domain.Transaction, int64, int, error) {

	var startDate, endDate time.Time

	if month == 0 {
		startDate = time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
		endDate = time.Date(year+1, 1, 1, 0, 0, 0, 0, time.UTC)
	} else {
		startDate = time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
		endDate = startDate.AddDate(0, 1, 0)
	}

	dateFilter := bson.M{
		"user_id": userId,
		"created_at": bson.M{
			"$gte": startDate,
			"$lt":  endDate,
		},
	}

	pipeline := tr.buildPipeline(dateFilter, newestFirstPage(page, limit)...)

	return tr.findtransactionUsingPipeline(ctx, pipeline, dateFilter, limit)
}

func (tr *TransactionRepository) GetTransactionsByType(
	ctx context.Context,
	userId string,
	page, limit uint64,
	transaction_type string,
) ([]domain.Transaction, int64, int, error) {

	typeFilter := bson.M{
		"user_id": userId,
		"type":    transaction_type,
	}

	pipeline := tr.buildPipeline(typeFilter, newestFirstPage(page, limit)...)

	return tr.findtransactionUsingPipeline(ctx, pipeline, typeFilter, limit)
}

func (tr *TransactionRepository) GetTransactionById(ctx context.Context, id string) (*domain.Transaction, error) {

	var transaction domain.Transaction
	objectId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}

	pipeline := tr.buildPipeline(bson.M{"_id": objectId})

	cursor, err := tr.db.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}

	defer cursor.Close(ctx)

	if cursor.Next(ctx) {
		if err := cursor.Decode(&transaction); err != nil {
			return nil, err
		}
		return &transaction, nil
	}

	return nil, domain.ErrDataNotFound
}

func (tr *TransactionRepository) CreateTransaction(ctx context.Context, transaction *domain.Transaction) (*domain.Transaction, error) {

	result, err := tr.db.InsertOne(ctx, transaction)

	if err != nil {
		return nil, err
	}

	transaction.ID = result.InsertedID.(primitive.ObjectID).Hex()

	return transaction, nil
}

func (tr *TransactionRepository) UpdateTransaction(ctx context.Context, id string, updatedTransaction *domain.Transaction) (*domain.Transaction, error) {

	objectId, err := primitive.ObjectIDFromHex(id)

	if err != nil {
		return nil, err
	}

	// Optional references that are no longer set must be removed, otherwise a
	// transaction that stops being a debt/exchange would keep its old link.
	// Empty references are left out of $set (nil + omitempty) and go to $unset.
	toSet := *updatedTransaction
	toSet.ID = ""
	toSet.Origin = nil
	toSet.Destination = nil

	unset := bson.M{}
	if toSet.OriginId == nil || *toSet.OriginId == "" {
		toSet.OriginId = nil
		unset["origin_id"] = ""
	}
	if toSet.DestinationId == nil || *toSet.DestinationId == "" {
		toSet.DestinationId = nil
		unset["destination_id"] = ""
	}
	if toSet.DebtId == nil || *toSet.DebtId == "" {
		toSet.DebtId = nil
		unset["debt_id"] = ""
	}

	update := bson.M{"$set": toSet}
	if len(unset) > 0 {
		update["$unset"] = unset
	}

	result, err := tr.db.UpdateOne(ctx, bson.M{"_id": objectId}, update)
	if err != nil {
		return nil, err
	}

	if result.MatchedCount == 0 {
		return nil, domain.ErrDataNotFound
	}

	updatedTransaction.ID = id

	return updatedTransaction, nil
}

func (tr *TransactionRepository) DeleteTransaction(ctx context.Context, id string) error {

	objectId, err := primitive.ObjectIDFromHex(id)

	if err != nil {
		return err
	}

	result, err := tr.db.DeleteOne(ctx, bson.M{"_id": objectId})

	if err != nil {
		return err
	}

	if result.DeletedCount == 0 {
		return domain.ErrDataNotFound
	}

	return nil
}

func (tr *TransactionRepository) DeleteTransactionsByUserId(ctx context.Context, id string) error {

	_, err := tr.db.DeleteMany(ctx, bson.M{"user_id": id})
	if err != nil {
		return err
	}

	return nil
}

// GetTransactionsByDebtId returns every transaction linked to the debt, most recent
// first, with its origin joined (same shape as the other listings).
func (tr *TransactionRepository) GetTransactionsByDebtId(ctx context.Context, debtId string) ([]domain.Transaction, error) {

	transactions := []domain.Transaction{}

	pipeline := tr.buildPipeline(
		bson.M{"debt_id": debtId},
		bson.D{{Key: "$sort", Value: bson.D{{Key: "created_at", Value: -1}}}},
	)

	cursor, err := tr.db.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}

	defer cursor.Close(ctx)

	for cursor.Next(ctx) {
		var transaction domain.Transaction
		if err := cursor.Decode(&transaction); err != nil {
			return nil, err
		}
		transactions = append(transactions, transaction)
	}

	if err := cursor.Err(); err != nil {
		return nil, err
	}

	return transactions, nil
}

func (tr *TransactionRepository) DeleteTransactionsByDebtId(ctx context.Context, debtId string) error {

	_, err := tr.db.DeleteMany(ctx, bson.M{"debt_id": debtId})
	if err != nil {
		return err
	}

	return nil
}

// findtransactionUsingPipeline runs the listing pipeline and counts the documents
// matching countFilter, which must be the same filter as the pipeline's $match
// so that totalDocuments and totalPages describe the filtered result.
func (tr *TransactionRepository) findtransactionUsingPipeline(
	ctx context.Context,
	pipeline mongo.Pipeline,
	countFilter bson.M,
	limit uint64,
) ([]domain.Transaction, int64, int, error) {

	var transactions []domain.Transaction

	total, err := tr.db.CountDocuments(ctx, countFilter)
	if err != nil {
		return nil, 0, 0, err
	}

	cursor, err := tr.db.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, 0, 0, err
	}

	defer cursor.Close(ctx)

	for cursor.Next(ctx) {
		var transaction domain.Transaction
		if err := cursor.Decode(&transaction); err != nil {
			return nil, 0, 0, err
		}
		transactions = append(transactions, transaction)
	}

	if err := cursor.Err(); err != nil {
		return nil, 0, 0, err
	}

	totalPages := int((total + int64(limit) - 1) / int64(limit))

	return transactions, total, totalPages, nil
}
