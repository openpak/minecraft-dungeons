package gameserver

import (
	"math"
)

type questDefinition struct {
	ID            string
	Title         string
	AreaTag       string
	TargetKills   int
	TargetBossTag string
	TargetChests  int
	XPReward      float32
	EmeraldReward float32
	SpringReward  float32
	DropRare      bool
}

var worldQuests = []questDefinition{
	{
		ID: "CA_CampSkirmish", Title: "Clear the Camp Perimeter",
		AreaTag: "SW.Area.Camp", TargetKills: 3,
		XPReward: 100, EmeraldReward: 50, SpringReward: 3, DropRare: true,
	},
	{
		ID: "CA_CampTreasure", Title: "Claim Camp Supplies",
		AreaTag: "SW.Area.Camp", TargetChests: 1,
		XPReward: 60, EmeraldReward: 35, SpringReward: 2,
	},
	{
		ID: "PLa2_PlainsHunt", Title: "Plains Patrol",
		AreaTag: "SW.Area.Plains.A2", TargetKills: 4,
		XPReward: 180, EmeraldReward: 100, SpringReward: 5, DropRare: true,
	},
	{
		ID: "FOa1_ForestBoss", Title: "Defeat the Forest Geomancer",
		AreaTag: "SW.Area.Forest.A1", TargetBossTag: "SW.Mob.Geomancer",
		XPReward: 250, EmeraldReward: 150, SpringReward: 8, DropRare: true,
	},
	{
		ID: "DEa1_FortHalls", Title: "Conquer Fortress Halls",
		AreaTag: "SW.Area.Desert.A1.FortHalls", TargetBossTag: "SW.Mob.Vanguard",
		XPReward: 350, EmeraldReward: 200, SpringReward: 10, DropRare: true,
	},
}

func hasCompletedQuestLocked(peer *cleanPeer, questID string) bool {
	for _, id := range peer.completedQuests {
		if id == questID {
			return true
		}
	}
	return false
}

func completeQuestLocked(peer *cleanPeer, q questDefinition) (leveledUp bool, droppedItem string) {
	peer.completedQuests = append(peer.completedQuests, q.ID)
	leveledUp = grantHeroXPLocked(peer, q.XPReward)
	peer.heroEmeralds = float32(math.Min(999999, float64(peer.heroEmeralds+q.EmeraldReward)))
	peer.heroSpringStones = float32(math.Min(999, float64(peer.heroSpringStones+q.SpringReward)))
	if q.DropRare {
		droppedItem = grantRolledLootLocked(peer, true)
	}
	// Advance activeQuestID to the next incomplete quest.
	peer.activeQuestID = ""
	for _, next := range worldQuests {
		if !hasCompletedQuestLocked(peer, next.ID) {
			peer.activeQuestID = next.ID
			break
		}
	}
	return leveledUp, droppedItem
}

func (s *session) onQuestMobKilled(peers []*cleanPeer, mob *mobEntity) {
	for _, p := range peers {
		var completed []questDefinition
		leveledUp := false
		dropped := ""
		s.mu.Lock()
		if p.questKills == nil {
			p.questKills = map[string]int{}
		}
		p.questKills[mob.AreaTag]++
		for _, q := range worldQuests {
			if hasCompletedQuestLocked(p, q.ID) {
				continue
			}
			if q.AreaTag != "" && q.AreaTag != mob.AreaTag {
				continue
			}
			done := false
			if q.TargetKills > 0 && p.questKills[q.AreaTag] >= q.TargetKills {
				done = true
			}
			if q.TargetBossTag != "" && mob.Arch.TypeTag == q.TargetBossTag {
				done = true
			}
			if done {
				lvl, item := completeQuestLocked(p, q)
				if lvl {
					leveledUp = true
				}
				if item != "" {
					dropped = item
				}
				completed = append(completed, q)
			}
		}
		s.mu.Unlock()
		for _, q := range completed {
			s.broker.log.Info("spicewood quest completed",
				"party", s.partyID, "quest", q.ID, "title", q.Title,
				"xp", q.XPReward, "emeralds", q.EmeraldReward, "item", dropped)
		}
		if len(completed) > 0 {
			s.syncHeroXP(p)
			s.syncHeroCurrency(p)
			if leveledUp {
				s.syncHeroHealth(p)
			}
			if dropped != "" {
				s.sendInventorySync(p)
			}
			s.saveHeroStateAsync(p)
		}
	}
}

func (s *session) onQuestChestOpened(peer *cleanPeer, chest *lootChestEntity) {
	var completed []questDefinition
	leveledUp := false
	dropped := ""
	s.mu.Lock()
	for _, q := range worldQuests {
		if hasCompletedQuestLocked(peer, q.ID) || q.TargetChests <= 0 {
			continue
		}
		if q.AreaTag != "" && q.AreaTag != chest.AreaTag {
			continue
		}
		lvl, item := completeQuestLocked(peer, q)
		if lvl {
			leveledUp = true
		}
		if item != "" {
			dropped = item
		}
		completed = append(completed, q)
	}
	s.mu.Unlock()
	for _, q := range completed {
		s.broker.log.Info("spicewood quest completed",
			"party", s.partyID, "quest", q.ID, "title", q.Title,
			"xp", q.XPReward, "emeralds", q.EmeraldReward)
	}
	if len(completed) > 0 {
		s.syncHeroXP(peer)
		s.syncHeroCurrency(peer)
		if leveledUp {
			s.syncHeroHealth(peer)
		}
		if dropped != "" {
			s.sendInventorySync(peer)
		}
		s.saveHeroStateAsync(peer)
	}
}

func (s *session) handleTrackOrActivateQuest(peer *cleanPeer, targetTags []string) {
	s.mu.Lock()
	chosen := peer.activeQuestID
	for _, q := range worldQuests {
		if !hasCompletedQuestLocked(peer, q.ID) {
			chosen = q.ID
			break
		}
	}
	if len(targetTags) > 0 && targetTags[0] != "" {
		chosen = targetTags[0]
	}
	peer.activeQuestID = chosen
	s.mu.Unlock()
	s.broker.log.Info("spicewood quest tracked/activated",
		"party", s.partyID, "quest", chosen)
	s.saveHeroStateAsync(peer)
}
