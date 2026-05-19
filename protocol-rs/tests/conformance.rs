//! The Rust codec must reproduce the exact golden bytes the Go codec wrote.

use exfil_protocol::*;

fn hex(bytes: &[u8]) -> String {
    bytes.iter().map(|b| format!("{:02x}", b)).collect()
}

/// Extract the `"hex"` value of the message object named `key` from the
/// corpus JSON. Each message object contains exactly one `"hex"` field, so
/// the first `"hex"` after the key name is that message's encoding.
fn corpus_hex(key: &str) -> String {
    let raw = std::fs::read_to_string(concat!(
        env!("CARGO_MANIFEST_DIR"),
        "/../protocol/corpus/messages.json"
    ))
    .expect("read corpus");
    let key_pos = raw.find(&format!("\"{key}\"")).expect("key present");
    let hex_pos = raw[key_pos..].find("\"hex\"").expect("hex field") + key_pos;
    let rest = &raw[hex_pos + 5..];
    let v_start = rest.find('"').unwrap() + 1;
    let v_end = rest[v_start..].find('"').unwrap();
    rest[v_start..v_start + v_end].to_string()
}

#[test]
fn hello_matches_corpus() {
    assert_eq!(hex(&encode_hello()), corpus_hex("hello"));
}

#[test]
fn welcome_matches_corpus() {
    assert_eq!(hex(&encode_welcome(2, 99)), corpus_hex("welcome"));
}

#[test]
fn input_matches_corpus() {
    let b = encode_input(Input { seq: 4242, move_x: 1, move_y: -1 });
    assert_eq!(hex(&b), corpus_hex("input"));
}

#[test]
fn snapshot_matches_corpus() {
    let s = Snapshot {
        tick: 99,
        ack_seq: 7,
        players: vec![SnapPlayer { slot: 0, pos_x: 100, pos_y: -200, health: 100 }],
    };
    assert_eq!(hex(&encode_snapshot(&s)), corpus_hex("snapshot"));
}
