package session

import "sync"

type NewMemeStep int

const (
	StepNone NewMemeStep = iota
	StepMedia
	StepTitle
	StepTags
	StepVoiceMedia
)

type MemeDraft struct {
	UUID            string
	Title           string
	FileID          string
	MediaType       string
	Tags            []string
	PublisherUserID int64
}

type AdminEditPending struct {
	UUID     string
	Mode     string // "title" or "tags"
	SenderID int64
}

type UserState struct {
	Step             NewMemeStep
	HasDraft         bool
	Draft            MemeDraft
	HasAdminEdit     bool
	PendingAdminEdit AdminEditPending
	VoiceChatID      int64
}

const numShards = 64

type shard struct {
	mu     sync.RWMutex
	states map[int64]*UserState
}

type Store struct {
	shards [numShards]shard
}

func NewStore() *Store {
	s := &Store{}
	for i := range s.shards {
		s.shards[i].states = make(map[int64]*UserState)
	}
	return s
}

func (s *Store) shardFor(userID int64) *shard {
	return &s.shards[uint64(userID)&(numShards-1)]
}

func (sh *shard) getOrCreateLocked(userID int64) *UserState {
	st, ok := sh.states[userID]
	if !ok {
		st = &UserState{}
		sh.states[userID] = st
	}
	return st
}

func (s *Store) StartNewMeme(userID int64) {
	sh := s.shardFor(userID)
	sh.mu.Lock()
	st := sh.getOrCreateLocked(userID)
	st.Step = StepMedia
	st.HasDraft = true
	st.Draft = MemeDraft{
		PublisherUserID: userID,
		Tags:            st.Draft.Tags[:0],
	}
	st.HasAdminEdit = false
	st.VoiceChatID = 0
	sh.mu.Unlock()
}

func (s *Store) StartVoiceConvert(userID, chatID int64) {
	sh := s.shardFor(userID)
	sh.mu.Lock()
	st := sh.getOrCreateLocked(userID)
	st.Step = StepVoiceMedia
	st.VoiceChatID = chatID
	st.HasDraft = false
	st.HasAdminEdit = false
	sh.mu.Unlock()
}

func (s *Store) GetVoiceChatID(userID int64) int64 {
	sh := s.shardFor(userID)
	sh.mu.RLock()
	var chatID int64
	if st, ok := sh.states[userID]; ok && st.Step == StepVoiceMedia {
		chatID = st.VoiceChatID
	}
	sh.mu.RUnlock()
	return chatID
}

func (s *Store) GetStep(userID int64) NewMemeStep {
	sh := s.shardFor(userID)
	sh.mu.RLock()
	var step NewMemeStep
	if st, ok := sh.states[userID]; ok {
		step = st.Step
	}
	sh.mu.RUnlock()
	return step
}

func (s *Store) SetMedia(userID int64, fileID, mediaType string) {
	sh := s.shardFor(userID)
	sh.mu.Lock()
	st := sh.getOrCreateLocked(userID)
	st.HasDraft = true
	st.Draft.PublisherUserID = userID
	st.Draft.FileID = fileID
	st.Draft.MediaType = mediaType
	st.Step = StepTitle
	sh.mu.Unlock()
}

func (s *Store) SetTitle(userID int64, title string) {
	sh := s.shardFor(userID)
	sh.mu.Lock()
	st := sh.getOrCreateLocked(userID)
	st.HasDraft = true
	st.Draft.PublisherUserID = userID
	st.Draft.Title = title
	st.Step = StepTags
	sh.mu.Unlock()
}

func (s *Store) SetTagsAndFinish(userID int64, uuid string, tags []string) *MemeDraft {
	sh := s.shardFor(userID)
	sh.mu.Lock()
	st := sh.getOrCreateLocked(userID)
	st.HasDraft = true
	st.Draft.PublisherUserID = userID
	st.Draft.UUID = uuid
	st.Draft.Tags = append(st.Draft.Tags[:0], tags...)
	st.Step = StepNone
	cp := st.Draft
	sh.mu.Unlock()
	return &cp
}

func (s *Store) GetDraft(userID int64) *MemeDraft {
	sh := s.shardFor(userID)
	sh.mu.RLock()
	st, ok := sh.states[userID]
	if !ok || !st.HasDraft {
		sh.mu.RUnlock()
		return nil
	}
	cp := st.Draft
	cp.Tags = append([]string(nil), st.Draft.Tags...)
	sh.mu.RUnlock()
	return &cp
}

func (s *Store) Clear(userID int64) {
	sh := s.shardFor(userID)
	sh.mu.Lock()
	delete(sh.states, userID)
	sh.mu.Unlock()
}

func (s *Store) SetPendingAdminEdit(userID int64, edit *AdminEditPending) {
	sh := s.shardFor(userID)
	sh.mu.Lock()
	st := sh.getOrCreateLocked(userID)
	if edit != nil {
		st.HasAdminEdit = true
		st.PendingAdminEdit = *edit
	} else {
		st.HasAdminEdit = false
	}
	sh.mu.Unlock()
}

func (s *Store) GetPendingAdminEdit(userID int64) *AdminEditPending {
	sh := s.shardFor(userID)
	sh.mu.RLock()
	st, ok := sh.states[userID]
	if !ok || !st.HasAdminEdit {
		sh.mu.RUnlock()
		return nil
	}
	cp := st.PendingAdminEdit
	sh.mu.RUnlock()
	return &cp
}

func (s *Store) ClearPendingAdminEdit(userID int64) {
	sh := s.shardFor(userID)
	sh.mu.Lock()
	if st, ok := sh.states[userID]; ok {
		st.HasAdminEdit = false
	}
	sh.mu.Unlock()
}
