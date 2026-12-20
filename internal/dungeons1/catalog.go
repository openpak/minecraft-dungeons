package dungeons1

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

//go:embed tower_mobs.json
var towerMobsRaw []byte

// GameID is the OpenPak Rewards game identifier for Minecraft Dungeons.
const GameID = "minecraft-dungeons"

// GameConfig returns the GET /dungeons/config/game adventure points payload.
func GameConfig() map[string]any {
	return map[string]any{
		"data": map[string]any{
			"version":   "1",
			"id":        "dungeons-liveops-v1",
			"namespace": "DUNGEONS",
			"adventurePointsConfiguration": map[string]any{
				"rewardSources": []map[string]any{
					{
						"type":         "MissionCompleted",
						"filterParts":  []any{},
						"scoreGranted": 250,
						"perCompleted": 1,
						"useFormula":   false,
					},
					{
						"type":         "TrialComplete",
						"filterParts":  []any{},
						"scoreGranted": 500,
						"perCompleted": 1,
						"useFormula":   false,
					},
					{
						"type":         "MobDeath",
						"filterParts":  []any{},
						"scoreGranted": 10,
						"perCompleted": 25,
						"useFormula":   false,
					},
					{
						"type":         "ChestOpened",
						"filterParts":  []any{},
						"scoreGranted": 25,
						"perCompleted": 1,
						"useFormula":   false,
					},
				},
				"rewardMultipliers": []map[string]any{
					{
						"type": "MissionDifficulty",
						"ladder": []map[string]any{
							{"part": 0, "multiplier": 1.0, "bonus": 0},
							{"part": 1, "multiplier": 1.5, "bonus": 50},
							{"part": 2, "multiplier": 2.0, "bonus": 150},
						},
					},
				},
			},
		},
	}
}

// SeasonReward defines one tier entry in a seasonal Adventure Hub ladder.
// Note: /dungeons/config/seasons expects "id" (while /dungeons/rewards expects "rewardId").
type SeasonReward struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	ItemID string `json:"itemId,omitempty"`
	Value  int64  `json:"value,omitempty"`
}

// SeasonTier defines an AP threshold and its free/paid rewards.
type SeasonTier struct {
	APRequired int64
	Free       []SeasonReward
	Paid       []SeasonReward
}

// SeasonDefinition holds a seasonal Adventure Hub configuration.
type SeasonDefinition struct {
	Name            string
	DisplayName     string
	Type            string // Season1 | Season2 | Season3
	EntitlementName string
	Tiers           []SeasonTier
}

func cosmeticReward(season, tag string) SeasonReward {
	return SeasonReward{
		ID:     season + ":" + tag,
		Type:   "Cosmetic",
		ItemID: tag,
		Value:  1,
	}
}

func buildSeasonTiers(season string, freeTags, paidTags []string) []SeasonTier {
	const totalTiers = 50
	tiers := make([]SeasonTier, totalTiers)
	for i := 0; i < totalTiers; i++ {
		tiers[i] = SeasonTier{
			APRequired: int64((i + 1) * 500),
			Free:       []SeasonReward{},
			Paid:       []SeasonReward{},
		}
	}
	// Distribute free cosmetics evenly across the 50 ranks, starting at rank 1.
	for idx, tag := range freeTags {
		slot := 0
		if len(freeTags) > 1 {
			slot = (idx * (totalTiers - 1)) / (len(freeTags) - 1)
		}
		tiers[slot].Free = append(tiers[slot].Free, cosmeticReward(season, tag))
	}
	// Put the first 50 paid cosmetics one per rank, and any remainder on late milestone ranks.
	for idx, tag := range paidTags {
		slot := idx
		if slot >= totalTiers {
			slot = totalTiers - 1 - (idx - totalTiers)
			if slot < 0 {
				slot = totalTiers - 1
			}
		}
		tiers[slot].Paid = append(tiers[slot].Paid, cosmeticReward(season, tag))
	}
	return tiers
}

// Seasons lists Season 1 (Cloudy Climb), Season 2 (Luminous Night), and
// Season 3 (Fauna Faire) with all 207 verified v1.17.0.0 seasonal cosmetics
// mapped across 50-rank Adventure Hub ladders.
var Seasons = []SeasonDefinition{
	{
		Name:            "Season1",
		DisplayName:     "Season1",
		Type:            "Endless",
		EntitlementName: "game_dungeons_adventure_pass_season_1",
		Tiers: buildSeasonTiers("s01",
			[]string{
				"game_dungeons_s01_free_cape_01",
				"game_dungeons_s01_free_pet_01",
				"game_dungeons_s01_free_skin_01",
				"game_dungeons_s01_free_emote_01",
				"game_dungeons_s01_free_healing_01",
				"game_dungeons_s01_free_level_up_01",
				"game_dungeons_s01_free_mob_01",
				"game_dungeons_s01_free_respawn_01",
				"game_dungeons_s01_free_pet_02",
				"game_dungeons_s01_free_skin_02",
				"game_dungeons_s01_free_emote_02",
				"game_dungeons_s01_free_level_up_02",
				"game_dungeons_s01_free_pet_03",
				"game_dungeons_s01_free_skin_03",
				"game_dungeons_s01_free_emote_03",
			},
			[]string{
				"game_dungeons_s01_premium_cape_01",
				"game_dungeons_s01_premium_pet_01",
				"game_dungeons_s01_premium_skin_01",
				"game_dungeons_s01_premium_emote_01",
				"game_dungeons_s01_premium_healing_01",
				"game_dungeons_s01_premium_level_up_01",
				"game_dungeons_s01_premium_mob_01",
				"game_dungeons_s01_premium_respawn_01",
				"game_dungeons_s01_premium_emote_02",
				"game_dungeons_s01_premium_pet_02",
				"game_dungeons_s01_premium_skin_02",
				"game_dungeons_s01_premium_healing_02",
				"game_dungeons_s01_premium_level_up_02",
				"game_dungeons_s01_premium_mob_02",
				"game_dungeons_s01_premium_respawn_02",
				"game_dungeons_s01_premium_emote_03",
				"game_dungeons_s01_premium_emote_04",
				"game_dungeons_s01_premium_pet_03",
				"game_dungeons_s01_premium_skin_03",
				"game_dungeons_s01_premium_healing_03",
				"game_dungeons_s01_premium_level_up_03",
				"game_dungeons_s01_premium_mob_03",
				"game_dungeons_s01_premium_respawn_03",
				"game_dungeons_s01_premium_emote_05",
				"game_dungeons_s01_premium_cape_02",
				"game_dungeons_s01_premium_emote_06",
				"game_dungeons_s01_premium_pet_04",
				"game_dungeons_s01_premium_skin_04",
				"game_dungeons_s01_premium_healing_04",
				"game_dungeons_s01_premium_level_up_04",
				"game_dungeons_s01_premium_mob_04",
				"game_dungeons_s01_premium_respawn_04",
				"game_dungeons_s01_premium_emote_07",
				"game_dungeons_s01_premium_emote_08",
				"game_dungeons_s01_premium_pet_05",
				"game_dungeons_s01_premium_skin_05",
				"game_dungeons_s01_premium_healing_05",
				"game_dungeons_s01_premium_level_up_05",
				"game_dungeons_s01_premium_mob_05",
				"game_dungeons_s01_premium_respawn_05",
				"game_dungeons_s01_premium_emote_09",
				"game_dungeons_s01_premium_emote_10",
				"game_dungeons_s01_premium_pet_06",
				"game_dungeons_s01_premium_skin_06",
				"game_dungeons_s01_premium_healing_06",
				"game_dungeons_s01_premium_level_up_06",
				"game_dungeons_s01_premium_respawn_06",
				"game_dungeons_s01_premium_emote_11",
				"game_dungeons_s01_premium_emote_12",
				"game_dungeons_s01_premium_skin_07",
			},
		),
	},
	{
		Name:            "Season2",
		DisplayName:     "Season2",
		Type:            "Endless",
		EntitlementName: "game_dungeons_adventure_pass_season_2",
		Tiers: buildSeasonTiers("s02",
			[]string{
				"game_dungeons_s02_free_cape_01",
				"game_dungeons_s02_free_pet_01",
				"game_dungeons_s02_free_skin_01",
				"game_dungeons_s02_free_emote_01",
				"game_dungeons_s02_free_healing_01",
				"game_dungeons_s02_free_level_up_01",
				"game_dungeons_s02_free_mob_01",
				"game_dungeons_s02_free_respawn_01",
				"game_dungeons_s02_free_pet_02",
				"game_dungeons_s02_free_skin_02",
				"game_dungeons_s02_free_emote_02",
				"game_dungeons_s02_free_level_up_02",
				"game_dungeons_s02_free_pet_03",
				"game_dungeons_s02_free_skin_03",
				"game_dungeons_s02_free_emote_03",
			},
			[]string{
				"game_dungeons_s02_premium_cape_01",
				"game_dungeons_s02_premium_pet_01",
				"game_dungeons_s02_premium_skin_01",
				"game_dungeons_s02_premium_emote_01",
				"game_dungeons_s02_premium_healing_01",
				"game_dungeons_s02_premium_level_up_01",
				"game_dungeons_s02_premium_mob_01",
				"game_dungeons_s02_premium_respawn_01",
				"game_dungeons_s02_premium_emote_02",
				"game_dungeons_s02_premium_pet_02",
				"game_dungeons_s02_premium_skin_02",
				"game_dungeons_s02_premium_healing_02",
				"game_dungeons_s02_premium_level_up_02",
				"game_dungeons_s02_premium_mob_02",
				"game_dungeons_s02_premium_respawn_02",
				"game_dungeons_s02_premium_emote_03",
				"game_dungeons_s02_premium_emote_04",
				"game_dungeons_s02_premium_pet_03",
				"game_dungeons_s02_premium_skin_03",
				"game_dungeons_s02_premium_healing_03",
				"game_dungeons_s02_premium_level_up_03",
				"game_dungeons_s02_premium_mob_03",
				"game_dungeons_s02_premium_respawn_03",
				"game_dungeons_s02_premium_emote_05",
				"game_dungeons_s02_premium_cape_02",
				"game_dungeons_s02_premium_emote_06",
				"game_dungeons_s02_premium_pet_04",
				"game_dungeons_s02_premium_skin_04",
				"game_dungeons_s02_premium_healing_04",
				"game_dungeons_s02_premium_level_up_04",
				"game_dungeons_s02_premium_mob_04",
				"game_dungeons_s02_premium_respawn_04",
				"game_dungeons_s02_premium_emote_07",
				"game_dungeons_s02_premium_emote_08",
				"game_dungeons_s02_premium_pet_05",
				"game_dungeons_s02_premium_skin_05",
				"game_dungeons_s02_premium_healing_05",
				"game_dungeons_s02_premium_level_up_05",
				"game_dungeons_s02_premium_mob_05",
				"game_dungeons_s02_premium_respawn_05",
				"game_dungeons_s02_premium_emote_09",
				"game_dungeons_s02_premium_emote_10",
				"game_dungeons_s02_premium_pet_06",
				"game_dungeons_s02_premium_skin_06",
				"game_dungeons_s02_premium_healing_06",
				"game_dungeons_s02_premium_level_up_06",
				"game_dungeons_s02_premium_respawn_06",
				"game_dungeons_s02_premium_emote_11",
				"game_dungeons_s02_premium_emote_12",
				"game_dungeons_s02_premium_pet_07",
				"game_dungeons_s02_premium_skin_07",
			},
		),
	},
	{
		Name:            "Season3",
		DisplayName:     "Season3",
		Type:            "Endless",
		EntitlementName: "game_dungeons_adventure_pass_season_3",
		Tiers: buildSeasonTiers("s03",
			[]string{
				"game_dungeons_s03_free_cape_01",
				"game_dungeons_s03_free_pet_01",
				"game_dungeons_s03_free_skin_01",
				"game_dungeons_s03_free_emote_01",
				"game_dungeons_s03_free_healing_01",
				"game_dungeons_s03_free_level_up_01",
				"game_dungeons_s03_free_mob_01",
				"game_dungeons_s03_free_respawn_01",
				"game_dungeons_s03_free_pet_02",
				"game_dungeons_s03_free_skin_02",
				"game_dungeons_s03_free_emote_02",
				"game_dungeons_s03_free_level_up_02",
				"game_dungeons_s03_free_pet_03",
				"game_dungeons_s03_free_pet_04",
				"game_dungeons_s03_free_pet_05",
				"game_dungeons_s03_free_pet_06",
				"game_dungeons_s03_free_pet_07",
				"game_dungeons_s03_free_skin_03",
				"game_dungeons_s03_free_emote_03",
			},
			[]string{
				"game_dungeons_s03_premium_cape_01",
				"game_dungeons_s03_premium_pet_01",
				"game_dungeons_s03_premium_skin_01",
				"game_dungeons_s03_premium_emote_01",
				"game_dungeons_s03_premium_healing_01",
				"game_dungeons_s03_premium_level_up_01",
				"game_dungeons_s03_premium_mob_01",
				"game_dungeons_s03_premium_respawn_01",
				"game_dungeons_s03_premium_emote_02",
				"game_dungeons_s03_premium_pet_02",
				"game_dungeons_s03_premium_skin_02",
				"game_dungeons_s03_premium_healing_02",
				"game_dungeons_s03_premium_level_up_02",
				"game_dungeons_s03_premium_mob_02",
				"game_dungeons_s03_premium_respawn_02",
				"game_dungeons_s03_premium_emote_03",
				"game_dungeons_s03_premium_emote_04",
				"game_dungeons_s03_premium_pet_03",
				"game_dungeons_s03_premium_skin_03",
				"game_dungeons_s03_premium_healing_03",
				"game_dungeons_s03_premium_level_up_03",
				"game_dungeons_s03_premium_mob_03",
				"game_dungeons_s03_premium_respawn_03",
				"game_dungeons_s03_premium_emote_05",
				"game_dungeons_s03_premium_cape_02",
				"game_dungeons_s03_premium_emote_06",
				"game_dungeons_s03_premium_pet_04",
				"game_dungeons_s03_premium_skin_04",
				"game_dungeons_s03_premium_healing_04",
				"game_dungeons_s03_premium_level_up_04",
				"game_dungeons_s03_premium_mob_04",
				"game_dungeons_s03_premium_respawn_04",
				"game_dungeons_s03_premium_emote_07",
				"game_dungeons_s03_premium_emote_08",
				"game_dungeons_s03_premium_pet_05",
				"game_dungeons_s03_premium_skin_05",
				"game_dungeons_s03_premium_healing_05",
				"game_dungeons_s03_premium_level_up_05",
				"game_dungeons_s03_premium_mob_05",
				"game_dungeons_s03_premium_respawn_05",
				"game_dungeons_s03_premium_emote_09",
				"game_dungeons_s03_premium_emote_10",
				"game_dungeons_s03_premium_pet_06",
				"game_dungeons_s03_premium_skin_06",
				"game_dungeons_s03_premium_healing_06",
				"game_dungeons_s03_premium_level_up_06",
				"game_dungeons_s03_premium_respawn_06",
				"game_dungeons_s03_premium_emote_11",
				"game_dungeons_s03_premium_emote_12",
				"game_dungeons_s03_premium_pet_07",
				"game_dungeons_s03_premium_pet_08",
				"game_dungeons_s03_premium_pet_09",
				"game_dungeons_s03_premium_pet_10",
				"game_dungeons_s03_premium_pet_11",
				"game_dungeons_s03_premium_pet_12",
				"game_dungeons_s03_premium_pet_13",
				"game_dungeons_s03_premium_skin_07",
			},
		),
	},
}

// SeasonsConfig builds GET /dungeons/config/seasons with all 3 seasonal
// adventures permanently open (unpersonalized default view).
func SeasonsConfig(now time.Time) map[string]any {
	return SeasonsConfigFor(now, nil)
}

// SeasonsConfigFor builds GET /dungeons/config/seasons. Any cosmetic the player
// owns in OpenPak Rewards that normally sits on a paid track is promoted into
// an open free slot on its season so it can be claimed directly without an
// external Adventure Pass entitlement. Non-seasonal OpenPak Rewards cosmetics
// (e.g. Anniversary and Spooky Fall items) are placed into open free slots on
// Season 3 (the default Adventure Hub tab) so every owned cosmetic is claimable.
func SeasonsConfigFor(now time.Time, ownedTags map[string]bool) map[string]any {
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	end := now.UTC().AddDate(5, 0, 0).Format(time.RFC3339)

	// Track which owned tags belong to Seasons 1..3 so any remaining owned tags
	// (Anniversary/Spooky) can be placed on Season 3's free track.
	seasonalTags := make(map[string]bool, 210)
	for _, s := range Seasons {
		for _, t := range s.Tiers {
			for _, rw := range t.Free {
				seasonalTags[rw.ItemID] = true
			}
			for _, rw := range t.Paid {
				seasonalTags[rw.ItemID] = true
			}
		}
	}
	var extraOwned []string
	for tag := range ownedTags {
		if !seasonalTags[tag] {
			extraOwned = append(extraOwned, tag)
		}
	}
	sort.Strings(extraOwned)

	placeOnFree := func(tiers []SeasonTier, rw SeasonReward) []SeasonTier {
		for i := range tiers {
			if len(tiers[i].Free) == 0 {
				tiers[i].Free = []SeasonReward{rw}
				return tiers
			}
		}
		// All existing free slots filled; append a new rank.
		nextAP := int64((len(tiers) + 1) * 500)
		return append(tiers, SeasonTier{
			APRequired: nextAP,
			Free:       []SeasonReward{rw},
			Paid:       []SeasonReward{},
		})
	}

	configs := make([]map[string]any, 0, len(Seasons))
	for _, s := range Seasons {
		tiers := make([]SeasonTier, len(s.Tiers))
		var promoted []SeasonReward
		for i, t := range s.Tiers {
			freeCopy := make([]SeasonReward, len(t.Free))
			copy(freeCopy, t.Free)
			paidCopy := make([]SeasonReward, 0, len(t.Paid))
			for _, rw := range t.Paid {
				if ownedTags[rw.ItemID] {
					promoted = append(promoted, rw)
				} else {
					paidCopy = append(paidCopy, rw)
				}
			}
			tiers[i] = SeasonTier{
				APRequired: t.APRequired,
				Free:       freeCopy,
				Paid:       paidCopy,
			}
		}
		for _, rw := range promoted {
			tiers = placeOnFree(tiers, rw)
		}
		if s.Name == "Season3" {
			for _, tag := range extraOwned {
				tiers = placeOnFree(tiers, SeasonReward{
					ID:     "openpak:" + tag,
					Type:   "Cosmetic",
					ItemID: tag,
					Value:  1,
				})
			}
		}

		ladder := make([]map[string]any, 0, len(tiers))
		for _, t := range tiers {
			ladder = append(ladder, map[string]any{
				"apRequired": t.APRequired,
				"rewards": map[string]any{
					"free": t.Free,
					"paid": t.Paid,
				},
			})
		}
		configs = append(configs, map[string]any{
			"name":                  s.Name,
			"displayName":           s.DisplayName,
			"type":                  s.Type,
			"startTime":             start,
			"endTime":               end,
			"seasonEntitlementName": s.EntitlementName,
			"rewardLadder":          ladder,
		})
	}
	return map[string]any{"configs": configs}
}

// Challenges builds GET /dungeons/challenges for the current ISO week.
func Challenges(now time.Time) map[string]any {
	now = now.UTC()
	year, week := now.ISOWeek()
	// Start of current ISO week (Monday 00:00 UTC)
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	weekStart := time.Date(now.Year(), now.Month(), now.Day()-(weekday-1), 0, 0, 0, 0, time.UTC)
	weekEnd := weekStart.AddDate(0, 0, 7)
	prefix := fmt.Sprintf("openpak-%04d-w%02d", year, week)
	return map[string]any{
		"namespace": "DUNGEONS",
		"challenges": []map[string]any{
			{
				"id":             prefix + "-missions",
				"name":           "Dungeon Delver",
				"descriptionKey": "weekly_complete_missions",
				"type":           "Weekly",
				"startTime":      weekStart.Format(time.RFC3339),
				"endTime":        weekEnd.Format(time.RFC3339),
				"objectives": []map[string]any{
					{"progressName": "missionsCompleted", "type": "MissionCompleted", "filterParts": []any{}, "requiredScore": 3},
				},
				"rewards": []map[string]any{
					{"id": prefix + "-missions-ap", "type": "Adventure_Points", "value": 1000},
				},
			},
			{
				"id":             prefix + "-mobs",
				"name":           "Arch-Illager's Bane",
				"descriptionKey": "weekly_defeat_mobs",
				"type":           "Weekly",
				"startTime":      weekStart.Format(time.RFC3339),
				"endTime":        weekEnd.Format(time.RFC3339),
				"objectives": []map[string]any{
					{"progressName": "mobsKilled", "type": "MobDeath", "filterParts": []any{}, "requiredScore": 250},
				},
				"rewards": []map[string]any{
					{"id": prefix + "-mobs-ap", "type": "Adventure_Points", "value": 1000},
				},
			},
			{
				"id":             prefix + "-trials",
				"name":           "Trial Seeker",
				"descriptionKey": "weekly_daily_trials",
				"type":           "Weekly",
				"startTime":      weekStart.Format(time.RFC3339),
				"endTime":        weekEnd.Format(time.RFC3339),
				"objectives": []map[string]any{
					{"progressName": "dailyTrialsCompleted", "type": "TrialComplete", "filterParts": []any{}, "requiredScore": 2},
				},
				"rewards": []map[string]any{
					{"id": prefix + "-trials-ap", "type": "Adventure_Points", "value": 1500},
				},
			},
		},
	}
}

type trialMission struct {
	Mission      string
	MissionGroup string
	Theme        string
}

var trialRotation = []trialMission{
	{"creeperwoods", "Mainland", "daily"},
	{"soggyswamp", "Mainland", "daily"},
	{"pumpkinpastures", "Mainland", "daily"},
	{"cacticanyon", "Mainland", "daily"},
	{"redstonemines", "Mainland", "daily"},
	{"fieryforge", "Mainland", "daily"},
	{"deserttemple", "Mainland", "daily"},
	{"highblockhalls", "Mainland", "daily"},
	{"obsidianpinnacle", "Mainland", "daily"},
}

// DailyTrials builds GET /trials/open/game/{game}/ and /trials/game/{game}/.
func DailyTrials(now time.Time, completed map[string]bool) map[string]any {
	now = now.UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	dayEnd := dayStart.Add(24 * time.Hour)
	dayKey := dayStart.Format("2006-01-02")
	dayIndex := int(dayStart.Unix() / 86400)

	trials := make([]map[string]any, 0, 3)
	for slot := 0; slot < 3; slot++ {
		m := trialRotation[(dayIndex+slot*3)%len(trialRotation)]
		id := fmt.Sprintf("openpak-trial-%s-%d", dayKey, slot+1)
		trials = append(trials, map[string]any{
			"id":             id,
			"type":           "daily",
			"startDate":      dayStart.Format("2006-01-02"),
			"endDate":        dayEnd.Format("2006-01-02"),
			"completed":      completed[id],
			"mission":        m.Mission,
			"extraChallenge": slot == 2,
			"missionGroup":   m.MissionGroup,
			"theme":          m.Theme,
			"rules": map[string]any{
				"modifiers": []any{},
				"rewards":   []any{},
			},
		})
	}
	return map[string]any{"trials": trials}
}

// TowerFloor describes one floor in a weekly 30-floor Tower configuration.
type TowerFloor struct {
	Tile                    string   `json:"tile"`
	Rewards                 []string `json:"rewards"`
	Challenges              []string `json:"challenges,omitempty"`
	FloorDifficultyIncrease *int     `json:"floorDifficultyIncrease,omitempty"`
}

func intPtr(v int) *int { return &v }

var defaultTowerFloors = []TowerFloor{
	{Tile: "twr_floor_bottom", Rewards: []string{"any", "melee", "ranged"}},
	{Tile: "twr_ot_floor_02", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_ot_floor_02_arena_easy"}},
	{Tile: "twr_ts_floor_03", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_ts_floor_03_arena_easy"}},
	{Tile: "twr_boss_02", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"tower_boss_mooshroommonstrosity"}, FloorDifficultyIncrease: intPtr(-5)},
	{Tile: "twr_crc_floor_03", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_crc_scattered_easy"}},
	{Tile: "twr_dt_floor_04", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_dt_arena_compact_easy"}},
	{Tile: "twr_ts_floor_06", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_ts_floor_06_arena_easy"}},
	{Tile: "twr_hh_floor_03", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_hh_arena_scattered_easy"}},
	{Tile: "twr_hh_floor_01", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_hh_arena_scattered_easy"}},
	{Tile: "twr_pp_floor_01", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_pp_arena_scattered_easy"}},
	{Tile: "twr_floor_sec3_01", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"tower_base_challenge_easy"}},
	{Tile: "twr_floor_sec2_02", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"tower_base_challenge_easy"}},
	{Tile: "twr_floor_sec1_02", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"tower_base_challenge_easy"}},
	{Tile: "twr_inhabitant_01", Rewards: []string{"any", "melee", "ranged"}},
	{Tile: "twr_boss_03", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"tower_boss_wickedwraith"}, FloorDifficultyIncrease: intPtr(-1)},
	{Tile: "twr_pp_floor_05", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_pp_arena_compact_medium"}},
	{Tile: "twr_ot_floor_05", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_ot_floor_05_arena_medium"}},
	{Tile: "twr_ew_floor_03", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_ew_floor_03_arena_medium"}},
	{Tile: "twr_bd_floor_06", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_bd_arena_compact_medium"}},
	{Tile: "twr_ew_floor_01", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_ew_floor_01_arena_medium"}},
	{Tile: "twr_bd_floor_03", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_bd_arena_scattered_medium"}},
	{Tile: "twr_inhabitant_03", Rewards: []string{"any", "melee", "ranged"}},
	{Tile: "twr_gs_floor_02", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_gs_arena_compact_medium"}},
	{Tile: "twr_gs_floor_05", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_gs_arena_scattered_medium"}},
	{Tile: "twr_gs_floor_01", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_gs_arena_scattered_hard"}},
	{Tile: "twr_inhabitant_02", Rewards: []string{"any", "melee", "ranged"}},
	{Tile: "twr_crc_floor_05", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_crc_compact_hard"}},
	{Tile: "twr_dt_floor_06", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"twr_dt_arena_compact_hard"}},
	{Tile: "twr_boss_01", Rewards: []string{"any", "melee", "ranged"}, Challenges: []string{"tower_boss_event_mobs_boss_mix_undead"}},
	{Tile: "twr_floor_top", Rewards: []string{"artefact", "melee", "ranged"}, Challenges: []string{""}},
}

// TowerConfig builds GET /dungeons/config/tower for the current ISO week with
// a full 30-floor layout (bottom, 3 bosses, 3 merchants, and top floor).
func TowerConfig(now time.Time) map[string]any {
	now = now.UTC()
	year, week := now.ISOWeek()
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	weekStart := time.Date(now.Year(), now.Month(), now.Day()-(weekday-1), 0, 0, 0, 0, time.UTC)
	weekEnd := weekStart.AddDate(0, 0, 7)
	id := fmt.Sprintf("openpak-tower-%04d-w%02d", year, week)
	return map[string]any{
		"id":         id,
		"activeFrom": weekStart.Format(time.RFC3339),
		"activeTo":   weekEnd.Format(time.RFC3339),
		"data": map[string]any{
			"config": map[string]any{
				"allow-duplicates": false,
				"seed":             15 + (week % 64),
				"floors":           defaultTowerFloors,
			},
		},
	}
}

// TowerMobGroups builds GET /dungeons/config/tower/mobgroups with the full
// 157-group Tower mob-group roster.
func TowerMobGroups(now time.Time) map[string]any {
	now = now.UTC()
	year, week := now.ISOWeek()
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	weekStart := time.Date(now.Year(), now.Month(), now.Day()-(weekday-1), 0, 0, 0, 0, time.UTC)
	weekEnd := weekStart.AddDate(0, 0, 7)
	return map[string]any{
		"id":         fmt.Sprintf("openpak-mobgroups-%04d-w%02d", year, week),
		"activeFrom": weekStart.Format(time.RFC3339),
		"activeTo":   weekEnd.Format(time.RFC3339),
		"data": map[string]any{
			"config": map[string]any{
				"mob-groups": json.RawMessage(towerMobsRaw),
			},
		},
	}
}

// InGameNews builds GET launchercontent.mojang.com/dungeonsNewsInGame/*.json.
func InGameNews() map[string]any {
	return map[string]any{
		"version": 1,
		"entries": []map[string]any{
			{
				"id":       "openpak-welcome",
				"title":    "Welcome to OpenPak",
				"body":     "Online co-op, Daily Trials, Seasonal Adventures, the Tower, cloud hero saves, and Rewards Shop cosmetics are live on OpenPak.",
				"category": "News",
				"image":    map[string]any{"url": ""},
			},
		},
	}
}

// MapPopupNews builds GET launchercontent.mojang.com/dungeonsMapPopupInGame/*.json.
func MapPopupNews() map[string]any {
	return map[string]any{
		"version": 1,
		"entries": []any{},
	}
}
