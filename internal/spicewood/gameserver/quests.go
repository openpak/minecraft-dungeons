package gameserver

import (
	"math"
)

type questDefinition struct {
	ID            string // Retail DT_QuestLibraries.json id (e.g. "CA00", "CA01", "CA02")
	LibraryIndex  uint8  // 0-based index in QuestDataCache::QuestIds (+0x908, 50 quests: 44 base + 6 R3; CA01=0, CA02=1, CA00=8)
	RootTaskIndex uint16 // Post-order index of root Sequence01 node in QuestDataCache::TaskIds (+0x918, 1073 nodes)
	SubGoalIndex  uint16 // Optional intermediate parent Sequence/Standard node between RootTaskIndex and TaskIndex
	TaskIndex     uint16 // Post-order index of primary UI-visible subgoal task in QuestDataCache::TaskIds (+0x918)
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

// worldQuests maps our authoritative progression chain to real Switch v1.2.2.0
// DT_QuestLibraries.json + DT_R3QuestLibraries.json quest IDs and verified
// post-order TaskIds indices (sub_48a4420 + sub_48a3040 + sub_48a2210: 50 quests,
// 1073 nodes, children appended before parent) with localized QuestTrackerLabels.csv
// entries so AQuestRunner displays authentic titles and progress on the Switch HUD.
var worldQuests = []questDefinition{
	{
		ID: "CA00", LibraryIndex: 8, RootTaskIndex: 244, TaskIndex: 214, Title: "Escape from Squid Coast",
		AreaTag: "SW.Area.Camp", TargetKills: 3,
		XPReward: 100, EmeraldReward: 50, SpringReward: 3, DropRare: true,
	},
	{
		ID: "CA01", LibraryIndex: 0, RootTaskIndex: 27, TaskIndex: 0, Title: "The Illagers from the Rift",
		AreaTag: "SW.Area.Town", TargetChests: 1,
		XPReward: 160, EmeraldReward: 85, SpringReward: 4, DropRare: true,
	},
	{
		ID: "CA02", LibraryIndex: 1, RootTaskIndex: 49, TaskIndex: 28, Title: "The Silence in Little Howl",
		AreaTag: "SW.Area.Plains.A1", TargetKills: 5,
		XPReward: 140, EmeraldReward: 70, SpringReward: 3,
	},
	{
		ID: "PLa2_S15_A", LibraryIndex: 32, RootTaskIndex: 746, SubGoalIndex: 736, TaskIndex: 734, Title: "Recycling Your Monstrosity",
		AreaTag: "SW.Area.Plains.A2", TargetKills: 4,
		XPReward: 180, EmeraldReward: 100, SpringReward: 5, DropRare: true,
	},
	{
		ID: "FOa1_S10_A", LibraryIndex: 24, RootTaskIndex: 534, TaskIndex: 526, Title: "The Cleric's Apprentice",
		AreaTag: "SW.Area.Forest.A1", TargetBossTag: "SW.Mob.Monstrosity.Moss",
		XPReward: 250, EmeraldReward: 150, SpringReward: 8, DropRare: true,
	},
	{
		ID: "DEa1_S12_A", LibraryIndex: 25, RootTaskIndex: 565, TaskIndex: 535, Title: "Illager Intelligence",
		AreaTag: "SW.Area.Desert.A1.FortHalls", TargetBossTag: "SW.Mob.SupremeEvoker",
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

func firstIncompleteQuestIDLocked(peer *cleanPeer) string {
	for _, q := range worldQuests {
		if !hasCompletedQuestLocked(peer, q.ID) {
			return q.ID
		}
	}
	if len(worldQuests) > 0 {
		return worldQuests[0].ID
	}
	return ""
}

func completeQuestLocked(peer *cleanPeer, q questDefinition) (leveledUp bool, droppedItem string) {
	peer.completedQuests = append(peer.completedQuests, q.ID)
	leveledUp = grantHeroXPLocked(peer, q.XPReward)
	peer.heroEmeralds = float32(math.Min(999999, float64(peer.heroEmeralds+q.EmeraldReward)))
	peer.heroSpringStones = float32(math.Min(999, float64(peer.heroSpringStones+q.SpringReward)))
	if q.DropRare {
		droppedItem = grantRolledLootLocked(peer, true)
	}
	peer.activeQuestID = firstIncompleteQuestIDLocked(peer)
	return leveledUp, droppedItem
}

func (s *session) onQuestMobKilled(peers []*cleanPeer, mob *mobEntity) {
	anyProgressed := false
	for _, p := range peers {
		var completed []questDefinition
		leveledUp := false
		dropped := ""
		s.mu.Lock()
		if p.questKills == nil {
			p.questKills = map[string]int{}
		}
		p.questKills[mob.AreaTag]++
		anyProgressed = true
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
		heroPos := p.spawnPos
		s.mu.Unlock()
		for _, q := range completed {
			s.broker.log.Info("spicewood quest completed",
				"party", s.partyID, "quest", q.ID, "title", q.Title,
				"xp", q.XPReward, "emeralds", q.EmeraldReward, "item", dropped)
			s.sendHeroGameplayCue(p, cuePickupDefault, heroPos, q.XPReward)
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
	if anyProgressed {
		s.broadcastQuestRunnerUpdate()
	}
}

func (s *session) onQuestChestOpened(peer *cleanPeer, chest *lootChestEntity) {
	var completed []questDefinition
	leveledUp := false
	dropped := ""
	s.mu.Lock()
	if peer.questChests == nil {
		peer.questChests = map[string]int{}
	}
	peer.questChests[chest.AreaTag]++
	for _, q := range worldQuests {
		if hasCompletedQuestLocked(peer, q.ID) || q.TargetChests <= 0 {
			continue
		}
		if q.AreaTag != "" && q.AreaTag != chest.AreaTag {
			continue
		}
		if peer.questChests[q.AreaTag] < q.TargetChests {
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
	heroPos := peer.spawnPos
	s.mu.Unlock()
	for _, q := range completed {
		s.broker.log.Info("spicewood quest completed",
			"party", s.partyID, "quest", q.ID, "title", q.Title,
			"xp", q.XPReward, "emeralds", q.EmeraldReward)
		s.sendHeroGameplayCue(peer, cuePickupDefault, heroPos, q.XPReward)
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
	s.broadcastQuestRunnerUpdate()
}

func (s *session) handleTrackOrActivateQuest(peer *cleanPeer, targetTags []string) {
	s.mu.Lock()
	chosen := firstIncompleteQuestIDLocked(peer)
	if len(targetTags) > 0 && targetTags[0] != "" {
		chosen = targetTags[0]
	}
	peer.activeQuestID = chosen
	s.mu.Unlock()
	s.broker.log.Info("spicewood quest tracked/activated",
		"party", s.partyID, "quest", chosen)
	s.broadcastQuestRunnerUpdate()
	s.saveHeroStateAsync(peer)
}
