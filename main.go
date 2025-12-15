package main

import (
	"fmt"
	"log"
	"net"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	Port        = "6969"
	safeMode    = true
	MessageRate = 1.08
	BanLimit    = 60.0
)

func sensitive(message string) string {
	if safeMode {
		return "[REDACTED]"
	} else {
		return message
	}
}

type MessageType int

const (
	ClientConnected MessageType = iota + 1
	ClientDisconnected
	NewMessage
)

type Message struct {
	Type MessageType
	Conn net.Conn
	Text string
}

type Client struct {
	Conn          net.Conn
	LastMessage   time.Time
	StrikeCounter int
	Username      string
}

func server(messages chan Message) {
	clients := map[string]*Client{}
	bannedList := map[string]time.Time{}
	for {
		msg := <-messages
		switch msg.Type {
		case ClientConnected:
			addr := msg.Conn.RemoteAddr().(*net.TCPAddr)
			bannedAt, banned := bannedList[addr.IP.String()]
			now := time.Now()
			if banned {
				if time.Since(bannedAt).Seconds() >= BanLimit {
					delete(bannedList, addr.IP.String())
					banned = false
				}
			}
			if !banned {
				log.Printf("Client (%s) has been connected\n", sensitive(addr.String()))
				// Allow immediate first message (username)
				clients[msg.Conn.RemoteAddr().String()] = &Client{
					Conn:        msg.Conn,
					LastMessage: time.Now().Add(-2 * time.Second),
				}
				msg.Conn.Write([]byte("Enter your username: "))
			} else {
				msg.Conn.Write([]byte(fmt.Sprintf("You are banned lil bro: %f secs left\n", BanLimit-(now.Sub(bannedAt).Seconds()))))
				msg.Conn.Close()
			}
		case ClientDisconnected:
			addrStr := msg.Conn.RemoteAddr().String()
			if client, ok := clients[addrStr]; ok {
				log.Printf("Client %s has been disconnected\n", sensitive(addrStr))
				if client.Username != "" {
					// Optional: Notify others that user left
					leaveMsg := fmt.Sprintf("%s has left the chat\n", client.Username)
					for _, c := range clients {
						if c.Conn.RemoteAddr().String() != addrStr && c.Username != "" {
							c.Conn.Write([]byte(leaveMsg))
						}
					}
				}
				delete(clients, addrStr)
			}
		case NewMessage:
			now := time.Now()
			Authoraddr := msg.Conn.RemoteAddr().String()

			author := clients[Authoraddr]
			if author != nil {
				if utf8.Valid([]byte(msg.Text)) {
					// Logic to handle username setting
					if author.Username == "" {
						username := strings.TrimSpace(msg.Text)
						if username == "" {
							author.Conn.Write([]byte("Username cannot be empty. Try again: "))
							continue
						}

						// Check uniqueness
						isUnique := true
						for _, client := range clients {
							if client.Username == username {
								isUnique = false
								break
							}
						}

						if !isUnique {
							author.Conn.Write([]byte("Username taken, try again: "))
						} else {
							author.Username = username
							author.LastMessage = now // Update last message time
							author.Conn.Write([]byte(fmt.Sprintf("Welcome %s!\n", username)))

							// Announce join
							joinMsg := fmt.Sprintf("%s has joined the chat\n", username)
							for _, client := range clients {
								if client.Conn.RemoteAddr().String() != Authoraddr && client.Username != "" {
									client.Conn.Write([]byte(joinMsg))
								}
							}
						}
						continue // Skip the rest of the message handling
					}

					if now.Sub(clients[Authoraddr].LastMessage).Seconds() >= MessageRate {
						log.Printf("Client %s sent message: %s\n", sensitive(Authoraddr), msg.Text)
						author.LastMessage = now
						author.StrikeCounter = 0

						// Format the message
						formattedMsg := fmt.Sprintf("[%s]: %s", author.Username, msg.Text)

						for _, client := range clients {
							if client.Conn.RemoteAddr().String() != Authoraddr && client.Username != "" {
								// Only send to clients who have set their username?
								// Or all connected clients?
								// Typically only those who are "logged in" (set username) should receive chat.
								// But the prompt says "people can use their own username while chatting so that we can distinguish who is talking".
								// It implies a chat room. Unregistered users probably shouldn't see chat or be seen.
								// I will restrict receiving messages to those with usernames.
								client.Conn.Write([]byte(formattedMsg))
							}
						}
					} else {
						author.StrikeCounter += 1
						if author.StrikeCounter >= 10 {
							msg.Conn.Write([]byte("You are banned lil bro\n"))
							bannedList[msg.Conn.RemoteAddr().(*net.TCPAddr).IP.String()] = now
							author.Conn.Close()
						}
					}
				} else {
					author.StrikeCounter += 1
					if author.StrikeCounter >= 10 {
						msg.Conn.Write([]byte("You are banned lil bro\n"))
						bannedList[msg.Conn.RemoteAddr().(*net.TCPAddr).IP.String()] = now
						author.Conn.Close()
					}
				}
			}
		}
	}
}

func client(conn net.Conn, messages chan Message) {
	buffer := make([]byte, 64)
	for {
		n, err := conn.Read(buffer)
		if err != nil {
			conn.Close()
			messages <- Message{
				Type: ClientDisconnected,
				Conn: conn,
			}
			return
		}
		text := string(buffer[0:n])
		messages <- Message{
			Type: NewMessage,
			Text: text,
			Conn: conn,
		}
	}
}

func main() {

	ln, err := net.Listen("tcp", ":"+Port)
	if err != nil {
		// handle error
		log.Fatalf("ERROR: Could not listen to port %s: %s\n", Port, sensitive(err.Error()))

	}
	log.Printf("Listening to TCP Connections on Port %s ....\n", Port)

	messages := make(chan Message)
	go server(messages)
	for {
		conn, err := ln.Accept()
		if err != nil {
			//handle error
			log.Printf("ERROR: Could not accept a connection: %s\n", sensitive(err.Error()))
		}
		log.Printf("Connection accepted from %s\n", sensitive(conn.RemoteAddr().String()))
		messages <- Message{
			Type: ClientConnected,
			Conn: conn,
		}
		go client(conn, messages)
	}
}
