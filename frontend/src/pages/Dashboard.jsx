import { useState, useEffect } from 'react'
import { Link } from 'react-router-dom'
import './Dashboard.css'

function Dashboard() {
  const [incidents, setIncidents] = useState([])
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    const fetchIncidents = async () => {
      try {
        const response = await fetch('/api/v1/incidents')
        const data = await response.json()
        setIncidents(data || [])
      } catch (err) {
        console.error('Failed to fetch incidents', err)
      } finally {
        setLoading(false)
      }
    }

    fetchIncidents()
    const interval = setInterval(fetchIncidents, 5000) // Poll every 5s
    return () => clearInterval(interval)
  }, [])

  if (loading) {
    return <div className="loading">Loading Live Feed...</div>
  }

  return (
    <div className="dashboard">
      <div className="dashboard-header">
        <h2>Active Incidents</h2>
        <div className="pulse-indicator">
          <span className="pulse-dot"></span>
          Live
        </div>
      </div>

      {incidents.length === 0 ? (
        <div className="empty-state glass-panel">
          <div className="icon">✓</div>
          <h3>All Systems Operational</h3>
          <p>No active incidents found at this time.</p>
        </div>
      ) : (
        <div className="incident-grid">
          {incidents.map(incident => (
            <Link to={`/incident/${incident.id}`} key={incident.id} className="incident-card glass-panel">
              <div className="card-header">
                <span className={`severity-badge severity-${incident.severity}`}>
                  {incident.severity}
                </span>
                <span className="state-badge">{incident.state}</span>
              </div>
              <div className="card-body">
                <h3>{incident.component_id}</h3>
                <p className="time">Started: {new Date(incident.created_at).toLocaleString()}</p>
              </div>
              <div className="card-footer">
                <span>View Details &rarr;</span>
              </div>
            </Link>
          ))}
        </div>
      )}
    </div>
  )
}

export default Dashboard
