package net2

import (
	"errors"
	"fmt"
	"log"
	"net"
	"sync"
	"time"
)

type StatusConnServer struct {
	listener *net.TCPListener
	Status
}

type StackError interface {
	error
	Stack() []byte
}

type OnSocketServer interface {
	OnSocket
	OnServerListen()
	OnServerErr(StackError)
	//这里OnServerClose始终会回调
	OnServerClose()
}

type ServerSocket struct {
	StatusConnServer
	onSocket OnSocketServer
	ttl      time.Duration //监听客户端读取超时时间，如果不需要有超时机制，可以设置为0
	rTtl     time.Duration

	chanAccept chan net.Conn
	chanStop   chan struct{}
	stopOnce   sync.Once
	closeOnce  sync.Once

	fd2Client sync.Map //string net2.Context.UnionId() -> *ClientSocket

	clientDataDecoder DataDecodeBase
	afterInit         AfterInit
	listenAddress     string

	agentPool sync.Pool
}

func (s *ServerSocket) SetAfterInit(afterInit AfterInit) {
	s.afterInit = afterInit
}

/*
连接上服务器回调
*/
func (s *ServerSocket) OnConnect(conn Conn) {
	//s.fd2Client.Store(conn.SessionId(), conn) //移到accept里
	s.onSocket.OnConnect(conn)
}

/*
只要我们曾经连接上服务器过，OnClose必定会回调。代表一个当前的socket已经关闭
*/
func (s *ServerSocket) OnClose(conn Conn, byLocalNotRemote bool) {
	s.onSocket.OnClose(conn, byLocalNotRemote)

	//取出来放到内存池中等待复用
	if agentV, ok := s.fd2Client.LoadAndDelete(conn.UnionId()); ok {
		if agent, ok := agentV.(*ClientSocket); ok && agent != nil {
			s.agentPool.Put(agent)
		}
	}
}

/*
连接超时,写入超时,读取超时回调，之后会调用OnClose
*/
func (s *ServerSocket) OnTimeout(conn Conn) {
	s.onSocket.OnTimeout(conn)
}

/*
网络错误回调，之后会调用OnClose
*/
func (s *ServerSocket) OnNetErr(conn Conn) {
	s.onSocket.OnNetErr(conn)
}

/*
接受到信息
@return 返回true表示可以继续热恋，false表示要分手了。
*/
func (s *ServerSocket) OnRecvMsg(conn Conn, buf []byte) bool {
	return s.onSocket.OnRecvMsg(conn, buf)
}

func (s *ServerSocket) Shutdown() {
	//停止服务器运行。
	s.stopOnce.Do(func() {
		if s.chanStop != nil {
			close(s.chanStop)
		}
	})
}

func (s *ServerSocket) Listen() error {
	if s.onSocket == nil {
		return ErrParam
	}
	//获取服务器监听ip地址
	ip, err := net.ResolveTCPAddr("", s.listenAddress)
	if err != nil {
		return err
	}

	//创建一个监听的socket
	s.listener, err = net.ListenTCP("tcp", ip)
	if err != nil {
		return err
	}

	s.chanStop = make(chan struct{})
	s.stopOnce = sync.Once{}
	s.closeOnce = sync.Once{}

	go s.reactor()
	return nil
}

func (s *ServerSocket) closeListener() {
	s.closeOnce.Do(func() {
		if s.listener != nil {
			if err := s.listener.Close(); err != nil {
				log.Printf("Close error=%v\n", err.Error())
			}
		}
	})
}

func (s *ServerSocket) close() {
	s.closeListener()
	s.onSocket.OnServerClose()
}

func (s *ServerSocket) reactor() {
	defer s.close()

	s.onSocket.OnServerListen()
	chanStop := s.chanStop
	go func() {
		for {
			clientConn, err := s.listener.Accept()
			if err != nil {
				select {
				case <-chanStop:
					return
				default:
				}
				if errors.Is(err, net.ErrClosed) {
					return
				}
				s.ChangeStatus(StatusError, err)
				s.onSocket.OnServerErr(s)
				return
			}
			select {
			case s.chanAccept <- clientConn:
			case <-chanStop:
				_ = clientConn.Close()
				return
			}
		}
	}()

loop:
	for {
		select {
		case clientConn := <-s.chanAccept:
			var agent *ClientSocket
			agentV := s.agentPool.Get()
			if agentV != nil {
				agent, _ = agentV.(*ClientSocket)
			}

			if agent == nil {
				agent = Agent(clientConn, s.ttl, s.rTtl, s, s.clientDataDecoder, s.afterInit)
			} else {
				agent.SetConnect(clientConn)
				agent.Init(s.clientDataDecoder, s.ttl, s.rTtl, s, agent, agent, s.afterInit)
			}

			if agent != nil {
				s.fd2Client.Store(agent.UnionId(), agent)
				agent.Reactor()
			}
		case <-chanStop:
			//先关闭监听的socket，避免继续接收连接
			s.closeListener()
			//关闭已经连接的
			s.fd2Client.Range(func(key, value any) bool {
				if agent, ok := value.(*ClientSocket); ok {
					go agent.Shutdown()
				}
				return true
			})
			break loop
		}
	}
}

func NewServerIp(ip string, port uint16, onSocket OnSocketServer, clientDDB DataDecodeBase) *ServerSocket {
	return NewServer(fmt.Sprintf("%s:%d", ip, port), time.Second*30, time.Second*30, onSocket, clientDDB)
}

/*
@ttl 客户端发送超时
@rTtl 客户端读取超时 0表示永远等待读取。
*/
func NewServer(address string, ttl time.Duration, rTtl time.Duration, onSocket OnSocketServer,
	clientDDB DataDecodeBase) *ServerSocket {
	ssb := &ServerSocket{}
	ssb.listenAddress = address
	ssb.onSocket = onSocket
	ssb.chanStop = make(chan struct{})
	ssb.chanAccept = make(chan net.Conn)
	ssb.clientDataDecoder = clientDDB
	ssb.ttl = ttl
	ssb.rTtl = rTtl
	return ssb
}
