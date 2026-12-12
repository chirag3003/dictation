//! JSON-RPC 2.0 plumbing for the Go sidecar: one message per line on its
//! stdin/stdout (ADR 0008). Pure functions, so they can be tested without
//! a process.
use serde_json::{json, Value};

/// Notification method the sidecar pushes Hub events under; its params
/// are one `HubEvent` of the contract (`EventMethod` in Go's
/// internal/bridge).
pub const EVENT_METHOD: &str = "event";

/// What one line from the sidecar can be.
#[derive(Debug, PartialEq)]
pub enum Incoming {
    /// An answer to a call, matched by id. `Err` is the sidecar's error
    /// object, whose message the Hub shows to the user.
    Response { id: u64, outcome: Result<Value, WireError> },
    /// A pushed event.
    Notification { method: String, params: Value },
}

/// The sidecar's JSON-RPC error object.
#[derive(Debug, Clone, PartialEq)]
pub struct WireError {
    pub code: i64,
    pub message: String,
}

/// Encodes one call as a line, without the trailing newline.
pub fn encode_call(id: u64, method: &str, params: Option<&Value>) -> String {
    let mut line = json!({ "jsonrpc": "2.0", "id": id, "method": method });
    if let Some(p) = params {
        line["params"] = p.clone();
    }
    line.to_string()
}

/// Parses one line from the sidecar. Shapes this end does not know are
/// None: the reader logs and drops them.
pub fn parse_line(line: &str) -> Option<Incoming> {
    let v: Value = serde_json::from_str(line).ok()?;
    if let Some(id) = v.get("id").and_then(Value::as_u64) {
        if let Some(err) = v.get("error") {
            return Some(Incoming::Response {
                id,
                outcome: Err(WireError {
                    code: err.get("code").and_then(Value::as_i64).unwrap_or(0),
                    message: err
                        .get("message")
                        .and_then(Value::as_str)
                        .unwrap_or("the helper reported an error")
                        .to_string(),
                }),
            });
        }
        return v.get("result").cloned().map(|result| Incoming::Response {
            id,
            outcome: Ok(result),
        });
    }
    let method = v.get("method").and_then(Value::as_str)?.to_string();
    Some(Incoming::Notification {
        method,
        params: v.get("params").cloned().unwrap_or(Value::Null),
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn encodes_calls_with_and_without_params() {
        assert_eq!(
            encode_call(1, "platform.info", None),
            r#"{"id":1,"jsonrpc":"2.0","method":"platform.info"}"#
        );
        assert_eq!(
            encode_call(2, "history.list", Some(&json!({"query": "x"}))),
            r#"{"id":2,"jsonrpc":"2.0","method":"history.list","params":{"query":"x"}}"#
        );
    }

    #[test]
    fn parses_a_result_response() {
        let got = parse_line(r#"{"jsonrpc":"2.0","id":7,"result":{"done":true}}"#);
        assert_eq!(
            got,
            Some(Incoming::Response {
                id: 7,
                outcome: Ok(json!({"done": true})),
            })
        );
    }

    #[test]
    fn parses_an_error_response() {
        let got = parse_line(r#"{"jsonrpc":"2.0","id":7,"error":{"code":-32601,"message":"no method"}}"#);
        assert_eq!(
            got,
            Some(Incoming::Response {
                id: 7,
                outcome: Err(WireError {
                    code: -32601,
                    message: "no method".into(),
                }),
            })
        );
    }

    #[test]
    fn parses_a_notification() {
        let got = parse_line(r#"{"jsonrpc":"2.0","method":"event","params":{"type":"engine.status","connection":"connected"}}"#);
        assert_eq!(
            got,
            Some(Incoming::Notification {
                method: EVENT_METHOD.into(),
                params: json!({"type": "engine.status", "connection": "connected"}),
            })
        );
    }

    #[test]
    fn drops_garbage_and_half_messages() {
        assert_eq!(parse_line("not JSON"), None);
        assert_eq!(parse_line(r#"{"jsonrpc":"2.0","id":1}"#), None);
        assert_eq!(parse_line(r#"{"jsonrpc":"2.0"}"#), None);
    }
}
