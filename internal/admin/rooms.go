package admin

import (
	"context"

	"github.com/v3danth/free-chat/internal/auth"
	"github.com/v3danth/free-chat/internal/moderation"
	"github.com/v3danth/free-chat/internal/rooms"
)

// RoomStore keeps the rooms admins open and close.
type RoomStore interface {
	Live(ctx context.Context) ([]rooms.Room, error)
	Open(ctx context.Context, name string, by uint64) (rooms.Room, error)
	Rename(ctx context.Context, id uint64, name string) (rooms.Room, error)
	Close(ctx context.Context, id uint64) error
}

// RoomHub shows a room change to everyone online at once.
type RoomHub interface {
	OpenRoom(r rooms.Room)
	RenameRoom(id uint64, name string)
	CloseRoom(id uint64) (name string)
	RoomSizes() map[uint64]int
}

// RoomRow is one open room on the desk.
type RoomRow struct {
	rooms.Room
	People int `json:"people"` // in the room right now
}

// Rooms lists the open rooms with how many people are in each.
func (s *Service) Rooms(ctx context.Context) ([]RoomRow, error) {
	live, err := s.rooms.Live(ctx)
	if err != nil {
		return nil, err
	}
	sizes := s.live.RoomSizes()
	list := make([]RoomRow, len(live))
	for i, r := range live {
		list[i] = RoomRow{Room: r, People: sizes[r.ID]}
	}
	return list, nil
}

// OpenRoom makes a room with a name rooms.ParseName accepted. The database
// goes first, so a room people can see always survives a restart.
func (s *Service) OpenRoom(ctx context.Context, actor auth.Identity, name string) (RoomRow, error) {
	r, err := s.rooms.Open(ctx, name, actor.UserID)
	if err != nil {
		return RoomRow{}, err
	}
	s.live.OpenRoom(r)
	return RoomRow{Room: r}, s.logRoom(ctx, actor, moderation.ActOpenRoom, r.ID, "opened "+r.Name)
}

func (s *Service) RenameRoom(ctx context.Context, actor auth.Identity, id uint64, name string) (RoomRow, error) {
	r, err := s.rooms.Rename(ctx, id, name)
	if err != nil {
		return RoomRow{}, err
	}
	s.live.RenameRoom(r.ID, r.Name)
	return RoomRow{Room: r, People: s.live.RoomSizes()[r.ID]}, s.logRoom(ctx, actor, moderation.ActRenameRoom, r.ID, "renamed to "+r.Name)
}

func (s *Service) CloseRoom(ctx context.Context, actor auth.Identity, id uint64) error {
	if err := s.rooms.Close(ctx, id); err != nil {
		return err
	}
	name := s.live.CloseRoom(id)
	return s.logRoom(ctx, actor, moderation.ActCloseRoom, id, "closed "+name)
}

func (s *Service) logRoom(ctx context.Context, actor auth.Identity, kind moderation.ActionKind, id uint64, detail string) error {
	return s.audit.Log(ctx, moderation.Action{ActorID: actor.UserID, Action: kind, TargetID: id, Detail: detail})
}
