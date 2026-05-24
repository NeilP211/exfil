//! The static map: wall rectangles. See protocol/SIMULATION.md (SIM_VERSION 3).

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

/// The map's walls. See protocol/SIMULATION.md (SIM_VERSION 3).
///
/// Eight segments form an outer ring around a central spawn room (interior
/// ~[58,142]^2) with four doorway gaps (north/south/east/west, each ~16u wide)
/// you peek around. The arena is 200x200; spawn is the centre (100,100).
pub const WALLS: [Wall; 8] = [
    wall(50, 50, 58, 92),    // top-left vertical
    wall(50, 50, 92, 58),    // top-left horizontal
    wall(142, 50, 150, 92),  // top-right vertical
    wall(108, 50, 150, 58),  // top-right horizontal
    wall(50, 108, 58, 150),  // bottom-left vertical
    wall(50, 142, 92, 150),  // bottom-left horizontal
    wall(142, 108, 150, 150), // bottom-right vertical
    wall(108, 142, 150, 150), // bottom-right horizontal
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
        // Inside W1 [50,50,58,92].
        assert!(point_in_wall(Fixed::from_int(54), Fixed::from_int(70)));
    }

    #[test]
    fn open_ground_is_clear() {
        assert!(!point_in_wall(Fixed::from_int(10), Fixed::from_int(90)));
    }
}
