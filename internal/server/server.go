package server

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"building-management/internal/models"

	"github.com/aarondl/sqlboiler/v4/boil"
	"github.com/aarondl/sqlboiler/v4/queries/qm"
	"github.com/gofiber/fiber/v2"
	_ "github.com/lib/pq"
)

//go:embed public/* migrations/*.sql
var content embed.FS

type Server struct {
	db *sql.DB
}

type buildingRequest struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

type apartmentRequest struct {
	BuildingID int    `json:"building_id"`
	Number     string `json:"number"`
	Floor      int    `json:"floor"`
	SQMeters   int    `json:"sq_meters"`
}

type buildingResponse struct {
	ID         int                 `json:"id"`
	Name       string              `json:"name"`
	Address    string              `json:"address"`
	Apartments []apartmentResponse `json:"apartments,omitempty"`
}

type apartmentResponse struct {
	ID         int    `json:"id"`
	BuildingID int    `json:"building_id"`
	Number     string `json:"number"`
	Floor      int    `json:"floor"`
	SqMeters   int    `json:"sq_meters"`
}

func Run() error {
	db, err := openDatabase()
	if err != nil {
		return err
	}
	defer db.Close()

	if err := runMigrations(db); err != nil {
		return err
	}

	boil.SetDB(db)

	app := NewApp(db)
	port := getenv("PORT", "8080")
	return app.Listen(":" + port)
}

func NewApp(db *sql.DB) *fiber.App {
	app := fiber.New(fiber.Config{
		AppName:      "Building Management System",
		ServerHeader: "building-management",
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			if fiberErr, ok := err.(*fiber.Error); ok {
				code = fiberErr.Code
			}
			return c.Status(code).JSON(fiber.Map{"error": err.Error()})
		},
	})

	s := &Server{db: db}
	s.routes(app)
	return app
}

func (s *Server) routes(app *fiber.App) {
	app.Get("/health", func(c *fiber.Ctx) error {
		if err := s.db.PingContext(c.Context()); err != nil {
			return fiber.NewError(fiber.StatusServiceUnavailable, err.Error())
		}
		return c.JSON(fiber.Map{"status": "ok"})
	})

	app.Get("/buildings", s.listBuildings)
	app.Get("/buildings/:id", s.getBuilding)
	app.Post("/buildings", s.upsertBuilding)
	app.Delete("/buildings/:id", s.deleteBuilding)

	app.Get("/apartments", s.listApartments)
	app.Get("/apartments/:id", s.getApartment)
	app.Get("/apartments/building/:buildingId", s.listApartmentsByBuilding)
	app.Post("/apartments", s.upsertApartment)
	app.Delete("/apartments/:id", s.deleteApartment)

	app.Get("/", embeddedFile("public/index.html", "text/html; charset=utf-8"))
	app.Get("/styles.css", embeddedFile("public/styles.css", "text/css; charset=utf-8"))
	app.Get("/app.js", embeddedFile("public/app.js", "application/javascript; charset=utf-8"))
	app.Get("/openapi.yaml", embeddedFile("public/openapi.yaml", "application/yaml; charset=utf-8"))
	app.Get("/swagger", embeddedFile("public/swagger.html", "text/html; charset=utf-8"))
}

func openDatabase() (*sql.DB, error) {
	dsn := getenv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/building_management?sslmode=disable")
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}

	var pingErr error
	for i := 0; i < 30; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		pingErr = db.PingContext(ctx)
		cancel()
		if pingErr == nil {
			return db, nil
		}
		time.Sleep(time.Second)
	}

	db.Close()
	return nil, fmt.Errorf("database not ready: %w", pingErr)
}

func runMigrations(db *sql.DB) error {
	schema, err := content.ReadFile("migrations/001_init.sql")
	if err != nil {
		return err
	}
	_, err = db.Exec(string(schema))
	return err
}

func (s *Server) listBuildings(c *fiber.Ctx) error {
	ctx := c.Context()
	mods := []qm.QueryMod{}
	if strings.EqualFold(c.Query("include"), "apartments") {
		mods = append(mods, qm.Load(models.BuildingRels.Apartments))
	}

	buildings, err := models.Buildings(mods...).All(ctx, s.db)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}

	out := make([]buildingResponse, 0, len(buildings))
	for _, building := range buildings {
		out = append(out, toBuildingResponse(building, building.R != nil))
	}
	return c.JSON(out)
}

func (s *Server) getBuilding(c *fiber.Ctx) error {
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}

	building, err := models.Buildings(
		models.BuildingWhere.ID.EQ(id),
		qm.Load(models.BuildingRels.Apartments),
	).One(c.Context(), s.db)
	if errors.Is(err, sql.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "building not found")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}

	return c.JSON(toBuildingResponse(building, true))
}

func (s *Server) upsertBuilding(c *fiber.Ctx) error {
	var req buildingRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Address = strings.TrimSpace(req.Address)
	if req.Name == "" || req.Address == "" {
		return fiber.NewError(fiber.StatusBadRequest, "name and address are required")
	}

	building, err := models.Buildings(models.BuildingWhere.Name.EQ(req.Name)).One(c.Context(), s.db)
	if errors.Is(err, sql.ErrNoRows) {
		building = &models.Building{Name: req.Name, Address: req.Address}
		if err := building.Insert(c.Context(), s.db, boil.Infer()); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, err.Error())
		}
		return c.Status(fiber.StatusCreated).JSON(toBuildingResponse(building, false))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}

	building.Address = req.Address
	if _, err := building.Update(c.Context(), s.db, boil.Infer()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(toBuildingResponse(building, false))
}

func (s *Server) deleteBuilding(c *fiber.Ctx) error {
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}

	building, err := models.FindBuilding(c.Context(), s.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "building not found")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	if _, err := building.Delete(c.Context(), s.db); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (s *Server) listApartments(c *fiber.Ctx) error {
	apartments, err := models.Apartments().All(c.Context(), s.db)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(toApartmentResponses(apartments))
}

func (s *Server) getApartment(c *fiber.Ctx) error {
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}

	apartment, err := models.FindApartment(c.Context(), s.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "apartment not found")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(toApartmentResponse(apartment))
}

func (s *Server) listApartmentsByBuilding(c *fiber.Ctx) error {
	buildingID, err := parseID(c, "buildingId")
	if err != nil {
		return err
	}

	apartments, err := models.Apartments(models.ApartmentWhere.BuildingID.EQ(buildingID)).All(c.Context(), s.db)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(toApartmentResponses(apartments))
}

func (s *Server) upsertApartment(c *fiber.Ctx) error {
	var req apartmentRequest
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid JSON body")
	}

	req.Number = strings.TrimSpace(req.Number)
	if req.BuildingID <= 0 || req.Number == "" || req.Floor < 0 || req.SQMeters <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "building_id, number, non-negative floor, and positive sq_meters are required")
	}

	if _, err := models.FindBuilding(c.Context(), s.db, req.BuildingID); errors.Is(err, sql.ErrNoRows) {
		return fiber.NewError(fiber.StatusBadRequest, "building_id does not exist")
	} else if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}

	apartment, err := models.Apartments(
		models.ApartmentWhere.BuildingID.EQ(req.BuildingID),
		models.ApartmentWhere.Number.EQ(req.Number),
	).One(c.Context(), s.db)
	if errors.Is(err, sql.ErrNoRows) {
		apartment = &models.Apartment{
			BuildingID: req.BuildingID,
			Number:     req.Number,
			Floor:      req.Floor,
			SQMeters:   req.SQMeters,
		}
		if err := apartment.Insert(c.Context(), s.db, boil.Infer()); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError, err.Error())
		}
		return c.Status(fiber.StatusCreated).JSON(toApartmentResponse(apartment))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}

	apartment.Floor = req.Floor
	apartment.SQMeters = req.SQMeters
	if _, err := apartment.Update(c.Context(), s.db, boil.Infer()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.JSON(toApartmentResponse(apartment))
}

func (s *Server) deleteApartment(c *fiber.Ctx) error {
	id, err := parseID(c, "id")
	if err != nil {
		return err
	}

	apartment, err := models.FindApartment(c.Context(), s.db, id)
	if errors.Is(err, sql.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, "apartment not found")
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	if _, err := apartment.Delete(c.Context(), s.db); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, err.Error())
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func toBuildingResponse(building *models.Building, includeApartments bool) buildingResponse {
	out := buildingResponse{
		ID:      building.ID,
		Name:    building.Name,
		Address: building.Address,
	}
	if includeApartments && building.R != nil {
		out.Apartments = toApartmentResponses(building.R.Apartments)
	}
	return out
}

func toApartmentResponses(apartments models.ApartmentSlice) []apartmentResponse {
	out := make([]apartmentResponse, 0, len(apartments))
	for _, apartment := range apartments {
		out = append(out, toApartmentResponse(apartment))
	}
	return out
}

func toApartmentResponse(apartment *models.Apartment) apartmentResponse {
	return apartmentResponse{
		ID:         apartment.ID,
		BuildingID: apartment.BuildingID,
		Number:     apartment.Number,
		Floor:      apartment.Floor,
		SqMeters:   apartment.SQMeters,
	}
}

func parseID(c *fiber.Ctx, name string) (int, error) {
	id, err := strconv.Atoi(c.Params(name))
	if err != nil || id <= 0 {
		return 0, fiber.NewError(fiber.StatusBadRequest, name+" must be a positive integer")
	}
	return id, nil
}

func embeddedFile(path string, contentType string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		body, err := content.ReadFile(path)
		if err != nil {
			return fiber.NewError(fiber.StatusNotFound, "file not found")
		}
		c.Set(fiber.HeaderContentType, contentType)
		return c.Send(body)
	}
}

func getenv(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}
