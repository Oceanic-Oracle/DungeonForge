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

## Quaternius Animated Monster Pack

- Official source: https://quaternius.com/packs/animatedmonster.html
- Author: Quaternius.
- Included file: `skeleton_quaternius.glb` (Skeleton), shared by the warrior, archer and cleric enemy variants.
- GLB distribution mirror: https://poly.pizza/m/yq5ATpujSt
- The original atlas, humanoid rig and 15 animation clips are retained. The core clips are renamed to `Skeleton_Attack`, `Skeleton_Death`, `Skeleton_Idle` and `Skeleton_Running`; the unused built-in dagger is removed, and the scene's 0.01 authoring units are normalized for raylib.
- License: CC0 1.0, https://creativecommons.org/publicdomain/zero/1.0/
- License notice: `licenses/Quaternius-Monsters.txt`.

## KayKit Dungeon Remastered 1.0

- Official source: https://github.com/KayKit-Game-Assets/KayKit-Dungeon-Remastered-1.0
- Download mirror: https://hydecogames.com/art/packs/kaykit-dungeon-remastered/
- Included files: `floor.glb`, `wall.glb`, `column.glb`, `torch.glb`, `banner.glb`, `barrel.glb`, `table.glb`, `chest.glb`, `rubble.glb`, `doorway.glb`.
- License copy: `licenses/KayKit-Dungeon-Remastered.txt`.

The GLB files retain their available materials, textures and animation clips. The renderer selects appropriate accessory meshes and animation clips, normalizes placement and scale at load time, blends clip transitions, and layers locomotion below attacks. No WoW or V Rising assets are used.
