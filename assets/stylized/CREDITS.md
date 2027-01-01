# Third-party 3D assets

The included character and dungeon models are by Kay Lousberg / KayKit and Quaternius. All are licensed under CC0 1.0. They may be used in personal and commercial projects. Attribution is optional; credit is retained here for provenance.

## Quaternius RPG Character Pack

- Official source: https://quaternius.com/packs/rpgcharacters.html
- Author: Quaternius.
- Included files: `warrior_quaternius.glb` (Warrior), `ranger_quaternius.glb` (Ranger), `cleric_quaternius.glb` (Cleric), with their original geometry, textures, rigs and animation clips.
- GLB distribution mirror: https://github.com/Hakhyun-Kim/constellation-defense/tree/main/assets/models
- License: CC0 1.0, https://creativecommons.org/publicdomain/zero/1.0/
- License notice: `licenses/Quaternius-RPG.txt`.

## KayKit Character Pack: Adventurers 1.0

- Official source: https://github.com/KayKit-Game-Assets/KayKit-Character-Pack-Adventures-1.0
- Download mirror: https://hydecogames.com/art/packs/kaykit-adventurers/
- Included files: `guardian.glb` and `knight.glb` (Knight), `ranger.glb` and `rogue.glb` (Rogue Hooded), `cleric.glb` and `mage.glb` (Mage), `arrow.gltf` with `arrow.bin` and `rogue_texture.png`.
- The `knight.glb`, `rogue.glb` and `mage.glb` copies provide animated weapon attachments for skeletons and remain available for future classes.
- License copy: `licenses/KayKit-Adventurers.txt`.

## KayKit Dungeon Remastered 1.0

- Official source: https://github.com/KayKit-Game-Assets/KayKit-Dungeon-Remastered-1.0
- Download mirror: https://hydecogames.com/art/packs/kaykit-dungeon-remastered/
- Included files: `floor.glb`, `wall.glb`, `column.glb`, `torch.glb`, `banner.glb`, `barrel.glb`, `table.glb`, `chest.glb`, `rubble.glb`, `doorway.glb`.
- License copy: `licenses/KayKit-Dungeon-Remastered.txt`.

The GLB files retain their available materials, textures and animation clips. The renderer selects appropriate accessory meshes and animation clips, normalizes placement and scale at load time, blends clip transitions, and layers locomotion below attacks. No WoW or V Rising assets are used.

## KayKit Character Pack: Skeletons 1.0

- Official source: https://github.com/KayKit-Game-Assets/KayKit-Character-Pack-Skeletons-1.0
- Download mirror: https://hydecogames.com/art/packs/kaykit-skeletons/
- Included files: `skeleton_warrior.glb`, `skeleton_archer.glb` (Skeleton Rogue), `skeleton_cleric.glb` (Skeleton Mage).
- License copy: `licenses/KayKit-Skeletons.txt`.

## DungeonForge battle traces and chest (26C–26D)

Original procedural bone meshes and stone-space blood textures in internal/render/remains.go, ironbound chest and relic icons in internal/render/chest.go, synthesized latch in internal/render/chorus.go. These ship inside the client. No external samples or textures are required for these additions.

## DungeonForge swarm (26B)

Original DungeonForge procedural geometry, vertex paint, UV layout, poses and synthesized audio. No third-party model or audio samples. The two compressed OBJ exports in swarm/ are dedicated to the public domain under CC0 1.0 (https://creativecommons.org/publicdomain/zero/1.0/). Each object is a reusable local part. The source and runtime assembly live in internal/render/swarm_mesh.go and internal/render/swarm.go. See SWARM_26.md for reproduction.

## DungeonForge 26E and 26F

Original runtime geometry, water shading, blade motion, fire and arrow effects in internal/render/basin.go, blade.go and volley.go. The existing Guardian rig and UI emblems are reused. No additional external assets or runtime files are required.

## DungeonForge 26G and 26H

Original procedural Morgrave model, vertex paint, UV texture and reliquary. The exports in king/ (two gzip-compressed OBJ sets of local parts and patina.png) are released under CC0 1.0 (https://creativecommons.org/publicdomain/zero/1.0/). See internal/render/king_mesh.go for geometry, king_pose.go for articulation and king_pose_test.go for the texture generator and export. The final metallic sound is synthesized in chorus.go without external samples.

## DungeonForge sanctuary props

Original procedural sanctuary fountain, prison cage and brazier revisions in
`internal/render/crypt_props.go`: faceted geometry, vertex paint and projected
UVs authored for DungeonForge. No new external models, textures or dependencies.
The existing water, lighting, flame effects, character meshes and animation
clips are unchanged.
