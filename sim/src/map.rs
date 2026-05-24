//! The static map: wall rectangles. See protocol/SIMULATION.md (SIM_VERSION 4).

use crate::fixed::Fixed;

/// An axis-aligned wall rectangle, in Q16.16 fixed-point.
pub struct Wall {
    pub min_x: Fixed,
    pub min_y: Fixed,
    pub max_x: Fixed,
    pub max_y: Fixed,
}

const fn wall(min_x: i32, min_y: i32, max_x: i32, max_y: i32) -> Wall {
    Wall {
        min_x: Fixed::from_int(min_x),
        min_y: Fixed::from_int(min_y),
        max_x: Fixed::from_int(max_x),
        max_y: Fixed::from_int(max_y),
    }
}

/// The map's walls. See protocol/SIMULATION.md (SIM_VERSION 4).
///
/// A 3x3 grid of rooms (200x200 arena) separated by internal walls broken with
/// ~18u doorway gaps, plus interior cover pillars — a maze of corridors and
/// corners to peek. Spawn is the centre (100,100); the centre room has four
/// doorways (N/S/E/W). Two grid lines run each axis: x in [63,68] & [132,137],
/// y in [63,68] & [132,137].
pub const WALLS: [Wall; 18] = [
    // Vertical grid line x[63,68], doorways at y~32 / y~100 / y~168:
    wall(63, 0, 68, 23),
    wall(63, 41, 68, 91),
    wall(63, 109, 68, 159),
    wall(63, 177, 68, 200),
    // Vertical grid line x[132,137], same doorway rows:
    wall(132, 0, 137, 23),
    wall(132, 41, 137, 91),
    wall(132, 109, 137, 159),
    wall(132, 177, 137, 200),
    // Horizontal grid line y[63,68], doorway at x~100:
    wall(0, 63, 91, 68),
    wall(109, 63, 200, 68),
    // Horizontal grid line y[132,137], doorway at x~100:
    wall(0, 132, 91, 137),
    wall(109, 132, 200, 137),
    // Interior cover pillars (centre room + four corner rooms):
    wall(82, 82, 92, 92),
    wall(108, 108, 118, 118),
    wall(28, 28, 40, 40),
    wall(160, 28, 172, 40),
    wall(28, 160, 40, 172),
    wall(160, 160, 172, 172),
];

/// Whether the point (x, y) lies inside any wall (closed interval).
pub fn point_in_wall(x: Fixed, y: Fixed) -> bool {
    WALLS.iter().any(|w| {
        x >= w.min_x && x <= w.max_x && y >= w.min_y && y <= w.max_y
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::fixed::Fixed;

    #[test]
    fn spawn_point_is_clear() {
        assert!(!point_in_wall(Fixed::from_int(100), Fixed::from_int(100)));
    }

    #[test]
    fn wall_interior_is_blocked() {
        // Inside the x[63,68] grid wall.
        assert!(point_in_wall(Fixed::from_int(65), Fixed::from_int(70)));
    }

    #[test]
    fn open_ground_is_clear() {
        assert!(!point_in_wall(Fixed::from_int(10), Fixed::from_int(90)));
    }
}
