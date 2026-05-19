//! The static map: wall rectangles. See protocol/SIMULATION.md (SIM_VERSION 2).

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

/// The map's walls. See protocol/SIMULATION.md (SIM_VERSION 2).
pub const WALLS: [Wall; 4] = [
    wall(20, 20, 25, 60),
    wall(75, 40, 80, 80),
    wall(35, 30, 65, 35),
    wall(40, 68, 60, 72),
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
        assert!(!point_in_wall(Fixed::from_int(50), Fixed::from_int(50)));
    }

    #[test]
    fn wall_interior_is_blocked() {
        // Inside wall 1 [20,20,25,60].
        assert!(point_in_wall(Fixed::from_int(22), Fixed::from_int(40)));
    }

    #[test]
    fn open_ground_is_clear() {
        assert!(!point_in_wall(Fixed::from_int(10), Fixed::from_int(90)));
    }
}
